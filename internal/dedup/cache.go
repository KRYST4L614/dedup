package dedup

import (
	"container/list"
	"context"
)

const DefaultCacheEntries = 8192

type candidateCache struct {
	limit, weight int
	order         *list.List
	items         map[string]*list.Element
}

type cacheItem struct {
	key    string
	chunks []Chunk
	weight int
}

func newCandidateCache(limit int) *candidateCache {
	return &candidateCache{limit: limit, order: list.New(), items: make(map[string]*list.Element)}
}

func (c *candidateCache) get(key string) ([]Chunk, bool) {
	e, ok := c.items[key]
	if !ok {
		return nil, false
	}

	c.order.MoveToFront(e)
	return e.Value.(cacheItem).chunks, true
}

func (c *candidateCache) put(key string, chunks []Chunk) {
	if e, ok := c.items[key]; ok {
		c.weight -= e.Value.(cacheItem).weight
		c.order.Remove(e)
		delete(c.items, key)
	}

	weight := len(chunks)
	if weight == 0 {
		weight = 1
	}

	if weight > c.limit {
		return
	}

	for c.weight+weight > c.limit {
		e := c.order.Back()
		item := e.Value.(cacheItem)
		delete(c.items, item.key)
		c.weight -= item.weight
		c.order.Remove(e)
	}

	item := cacheItem{key: key, chunks: append([]Chunk(nil), chunks...), weight: weight}
	c.items[key] = c.order.PushFront(item)
	c.weight += weight
}

func (s *Service) candidates(ctx context.Context, algorithm string, hashes []string) (map[string][]Chunk, error) {
	if s.CacheEntries > 0 && (s.cache == nil || s.cache.limit != s.CacheEntries) {
		s.cache = newCandidateCache(s.CacheEntries)
	}

	if s.CacheEntries <= 0 {
		s.cache = nil
	}

	result := make(map[string][]Chunk, len(hashes))

	var missing []string

	for _, h := range hashes {
		if _, seen := result[h]; seen {
			continue
		}

		result[h] = nil
		if s.cache != nil {
			if chunks, ok := s.cache.get(algorithm + "/" + h); ok {
				s.CacheHits++
				result[h] = chunks
				continue
			}
		}

		missing = append(missing, h)
	}

	if len(missing) > 0 {
		s.CandidateQueries++
		chunks, err := s.Repo.Candidates(ctx, algorithm, missing)
		if err != nil {
			return nil, err
		}

		for _, c := range chunks {
			result[c.Hash] = append(result[c.Hash], c)
		}

		if s.cache != nil {
			for _, h := range missing {
				s.cache.put(algorithm+"/"+h, result[h])
			}
		}
	}

	return result, nil
}
