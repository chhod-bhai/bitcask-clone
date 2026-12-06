package store

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/chhod-bhai/bitcask-clone/model"
)

type store struct {
	keydir       map[string]model.KeydirEntry
	files        map[uint32]*os.File
	activeFileID uint32
	writeOffset  int64
	storePath    string
}

type Store interface {
	Put(key, value string) error
	Get(key string) (string, error)
	Delete(key string) error
	Close() error
	Merge(directoryPath string, options any) error
	RebuildIndex() error
}

func Open(storePath string) Store {
	file, err := os.OpenFile(storePath, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0644)
	if err != nil {
		// TODO: proper error handling
		panic(err)
	}
	activeFileId := uint32(file.Fd())
	storeInstance := store{
		keydir: map[string]model.KeydirEntry{},
		files:  map[uint32]*os.File{},
	}
	storeInstance.activeFileID = activeFileId
	storeInstance.files[activeFileId] = file
	// fileInfo, _ := file.Stat()
	// storeInstance.writeOffset = fileInfo.Size()
	storeInstance.storePath = storePath
	// populate keyDir using the store files here
	return &storeInstance
}

// Merge implements [Store].
func (s *store) Merge(directoryPath string, options any) error {
	panic("unimplemented")
}

// Close implements [Store].
func (s *store) Close() error {
	mainFile, found := s.files[s.activeFileID]
	if !found {
		// file not open
		panic("file not found for closing")
	}
	return mainFile.Close()
}

// Delete implements [Store].
func (s *store) Delete(key string) error {
	now := time.Now().Unix()
	_, found := s.keydir[key]
	if !found {
		return errors.New("Cannot delete key that does not exist")
	}

	logEntry := model.NewTombstone(uint32(now), key)
	if err := s.putEntry(key, logEntry); err != nil {
		return err
	}
	delete(s.keydir, key)
	return nil
}

// Get implements [Store].
func (s *store) Get(key string) (string, error) {
	entryPtr, found := s.keydir[key]
	if !found {
		return "", nil
	}
	f, _ := s.files[entryPtr.FileID]
	// currently assume there is only 1 file and its always present in open files
	val := make([]byte, entryPtr.RecordSize)
	_, err := f.ReadAt(val, entryPtr.Offset)
	if err != nil {
		// error reading from file
		return "", err
	}
	le, err := model.DecodeLogEntry(val)
	if err != nil {
		// error decoding logEntry
		return "", err
	}
	return le.Value, nil
}

// Put implements [Store].
func (s *store) Put(key string, value string) error {
	if value == "" {
		return errors.New("Value cannot be empty while putting a record")
	}
	now := time.Now().Unix()
	logEntry := model.NewLogEntry(uint32(now), key, value)
	return s.putEntry(key, logEntry)
}

func (s *store) putEntry(key string, le model.LogEntry) error {
	file := s.files[s.activeFileID]
	bytesWritten, err := file.Write(le.Encode())
	if err != nil {
		return err
	}
	if bytesWritten < len(le.Value) {
		// TODO: handle partial writes later
		return io.ErrShortWrite
	}
	keyDirEntry := model.KeydirEntry{
		FileID:     s.activeFileID,
		Offset:     s.writeOffset,
		RecordSize: uint32(int(model.HeaderSize) + len(key) + len(le.Value)),
		Timestamp:  uint32(le.Timestamp),
	}
	s.writeOffset += int64(bytesWritten)
	s.keydir[key] = keyDirEntry
	return nil
}

func (s *store) RebuildIndex() error {
	file, found := s.files[s.activeFileID]
	if !found {
		panic("active file not open")
	}

	fileStats, _ := file.Stat()
	for s.writeOffset < fileStats.Size() {
		keyLenBuf := make([]byte, model.KeyLenSize)
		valLenBuf := make([]byte, model.ValLenSize)

		_, err := file.ReadAt(keyLenBuf, s.writeOffset+int64(model.CRCSize)+int64(model.TimestampSize))
		if err != nil {
			panic(err)
		}
		_, err = file.ReadAt(valLenBuf, s.writeOffset+int64(model.CRCSize)+int64(model.TimestampSize)+int64(model.KeyLenSize))
		if err != nil {
			panic(err)
		}
		totalLength := model.HeaderSize + binary.BigEndian.Uint32(keyLenBuf) + binary.BigEndian.Uint32(valLenBuf)
		fmt.Printf("totalLEngth: %d\n", totalLength)

		logEntry := make([]byte, totalLength)
		_, err = file.ReadAt(logEntry, s.writeOffset)
		if err != nil {
			panic(err)
		}
		le, err := model.DecodeLogEntry(logEntry)
		if err != nil {
			panic(err)
		}

		if model.IsTombstone(le) {
			delete(s.keydir, le.Key)
			s.writeOffset += int64(totalLength)
			continue
		}
		keyDirEntry := model.KeydirEntry{
			FileID:     s.activeFileID,
			Offset:     s.writeOffset,
			RecordSize: totalLength,
			Timestamp:  le.Timestamp,
		}
		s.keydir[le.Key] = keyDirEntry
		s.writeOffset += int64(totalLength)
	}

	return nil
}
