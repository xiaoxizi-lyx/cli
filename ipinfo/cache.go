package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"sort"
	"time"

	"go.etcd.io/bbolt"
)

const (
	II_CACHE_VTYPE_STRING = iota
	II_CACHE_VTYPE_MAP
	II_CACHE_VTYPE_IPLARK = 10
	II_CACHE_VTYPE_LITE   = 11
)

var II_CACHE_BUCKET []byte = []byte("ii")

type BoltdbCache struct {
	db *bbolt.DB
}

type CacheItem struct {
	LastAccessed time.Time `json:"lat"`
	Created      time.Time `json:"cr"`
}

type CacheItemString struct {
	CacheItem
	Data string `json:"d"`
}

type CacheItemMap struct {
	CacheItem
	Data map[string]interface{} `json:"d"`
}

type CacheItemIPLark struct {
	CacheItem
	Data *IPLarkResult `json:"d"`
}

type CacheItemLite struct {
	CacheItem
	Data *IPInfoLiteResult `json:"d"`
}

// BoltdbCachePath returns the path to the cache database file.
func BoltdbCachePath() (string, error) {
	confDir, err := getConfigDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(confDir, "cache.boltdb"), nil
}

// NewBoltdbCache creates a new Boltdb-based cache.
func NewBoltdbCache() (*BoltdbCache, error) {
	path, err := BoltdbCachePath()
	if err != nil {
		return nil, err
	}

	db, err := bbolt.Open(path, 0660, nil)
	if err != nil {
		return nil, fmt.Errorf("error opening database: %w", err)
	}

	err = db.Update(func(t *bbolt.Tx) error {
		_, err := t.CreateBucketIfNotExists(II_CACHE_BUCKET)
		if err != nil {
			return fmt.Errorf("error creating root db bucket: %w", err)
		}
		return nil
	})
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("error setting up db: %w", err)
	}

	return &BoltdbCache{db: db}, nil
}

func (c *BoltdbCache) Close() error {
	if c == nil || c.db == nil {
		return nil
	}
	return c.db.Close()
}

// Get returns the value associated with key if present and unexpired.
func (c *BoltdbCache) Get(key string) (interface{}, error) {
	var i interface{}
	var created time.Time
	err := c.db.View(func(t *bbolt.Tx) error {
		val := t.Bucket(II_CACHE_BUCKET).Get([]byte(key))
		if val == nil {
			return errors.New("key does not exist")
		}

		var err error
		_, created, i, err = c.decode(val)
		return err
	})
	if err != nil {
		return nil, err
	}

	if time.Since(created) > 24*time.Hour {
		err := c.del(key)
		if err == nil {
			err = errors.New("key does not exist")
		}
		return nil, err
	}

	_ = c.set(key, CacheItem{LastAccessed: time.Now(), Created: created}, i)
	return i, nil
}

// Set stores key mapped to val.
func (c *BoltdbCache) Set(key string, val interface{}) error {
	if c.isTooFull() {
		c.delBulk()
	}

	now := time.Now()
	return c.set(key, CacheItem{LastAccessed: now, Created: now}, val)
}

func (c *BoltdbCache) encode(
	lat time.Time,
	created time.Time,
	d interface{},
) ([]byte, error) {
	var t byte
	var i interface{}

	cacheItem := CacheItem{
		LastAccessed: lat,
		Created:      created,
	}
	switch dConcrete := d.(type) {
	case string:
		t = II_CACHE_VTYPE_STRING
		i = CacheItemString{CacheItem: cacheItem, Data: dConcrete}
	case map[string]interface{}:
		t = II_CACHE_VTYPE_MAP
		i = CacheItemMap{CacheItem: cacheItem, Data: dConcrete}
	case *IPLarkResult:
		t = II_CACHE_VTYPE_IPLARK
		i = CacheItemIPLark{CacheItem: cacheItem, Data: dConcrete}
	case *IPInfoLiteResult:
		t = II_CACHE_VTYPE_LITE
		i = CacheItemLite{CacheItem: cacheItem, Data: dConcrete}
	default:
		return nil, fmt.Errorf("unrecognized type '%v' in cache encoding", reflect.TypeOf(d))
	}

	dEncoded, err := json.Marshal(i)
	if err != nil {
		return nil, fmt.Errorf("could not encode bytes: %w", err)
	}

	dEncoded = append(dEncoded, t)
	return dEncoded, nil
}

func (c *BoltdbCache) decode(
	data []byte,
) (time.Time, time.Time, interface{}, error) {
	if len(data) == 0 {
		return time.Now(), time.Now(), nil, errors.New("empty cache entry")
	}

	t := data[len(data)-1]
	data = data[:len(data)-1]

	var err error
	switch t {
	case II_CACHE_VTYPE_STRING:
		i := CacheItemString{}
		err = json.Unmarshal(data, &i)
		if err == nil {
			return i.LastAccessed, i.Created, i.Data, nil
		}
	case II_CACHE_VTYPE_MAP:
		i := CacheItemMap{}
		err = json.Unmarshal(data, &i)
		if err == nil {
			return i.LastAccessed, i.Created, i.Data, nil
		}
	case II_CACHE_VTYPE_IPLARK:
		i := CacheItemIPLark{}
		err = json.Unmarshal(data, &i)
		if err == nil {
			return i.LastAccessed, i.Created, i.Data, nil
		}
	case II_CACHE_VTYPE_LITE:
		i := CacheItemLite{}
		err = json.Unmarshal(data, &i)
		if err == nil {
			return i.LastAccessed, i.Created, i.Data, nil
		}
	default:
		err = fmt.Errorf("unrecognized type '%v' in cache decoding", t)
	}

	return time.Now(), time.Now(), nil, err
}

func (c *BoltdbCache) del(key string) error {
	return c.db.Update(func(t *bbolt.Tx) error {
		err := t.Bucket(II_CACHE_BUCKET).Delete([]byte(key))
		if err != nil {
			return fmt.Errorf("something went wrong while deleting cache: %w", err)
		}
		return nil
	})
}

func (c *BoltdbCache) set(
	key string,
	item CacheItem,
	val interface{},
) error {
	d, err := c.encode(item.LastAccessed, item.Created, val)
	if err != nil {
		return err
	}

	return c.db.Update(func(t *bbolt.Tx) error {
		err := t.Bucket(II_CACHE_BUCKET).Put([]byte(key), d)
		if err != nil {
			return fmt.Errorf("error in adding data: %w", err)
		}
		return nil
	})
}

func (c *BoltdbCache) isTooFull() bool {
	var dbsize int64
	c.db.View(func(t *bbolt.Tx) error {
		dbsize = t.Size()
		return nil
	})
	return dbsize > 1024*1024*1024 // 1 GB
}

type latKey struct {
	k   string
	lat time.Time
}

type latKeys []latKey

func (s latKeys) Len() int           { return len(s) }
func (s latKeys) Less(i, j int) bool { return s[i].lat.Before(s[j].lat) }
func (s latKeys) Swap(i, j int)      { s[i], s[j] = s[j], s[i] }

func (c *BoltdbCache) delBulk() {
	c.db.Update(func(t *bbolt.Tx) error {
		bucket := t.Bucket(II_CACHE_BUCKET)

		lats := make(latKeys, 0, bucket.Stats().KeyN)
		err := bucket.ForEach(func(k, v []byte) error {
			lat, _, _, err := c.decode(v)
			if err != nil {
				// skip unrecognizable legacy entries.
				return nil
			}
			lats = append(lats, latKey{k: string(k), lat: lat})
			return nil
		})
		if err != nil {
			return err
		}

		sort.Sort(lats)
		upperLimit := len(lats)
		if upperLimit > 10000 {
			upperLimit = 10000
		}
		for i := 0; i < upperLimit; i++ {
			if err := bucket.Delete([]byte(lats[i].k)); err != nil {
				return err
			}
		}
		return nil
	})
}
