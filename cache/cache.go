package cache

import (
	"container/list"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/scenery/mediax/config"
)

// 首页缓存: home:{subject_type}
// 首页总结缓存: home_summary:{subject_type}
// 分类首页缓存: page:{subject_type}:{status}:{sort_by}
// 分类总数缓存: count:{subject_type}
// 条目缓存: subject:{uuid}
// 搜索缓存: search:{query_hash}
// 系列与标签索引缓存: taxonomy:index
// 个人统计缓存: user_rows:{subject_type}
type CacheItem struct {
	Value      interface{}
	Expiration time.Time
}

var (
	mu                sync.RWMutex
	cacheItems        = make(map[string]CacheItem)
	cacheSubjectOrder = list.New() // FIFO list for subject cache
	cacheSubjectIndex = make(map[string]*list.Element)
)

// 获取缓存项
func GetCache(key string) (interface{}, bool) {
	mu.RLock()
	item, found := cacheItems[key]
	mu.RUnlock()
	if !found {
		return nil, false
	}

	if time.Now().After(item.Expiration) {
		mu.Lock()
		if current, ok := cacheItems[key]; ok && time.Now().After(current.Expiration) {
			deleteLocked(key)
		}
		mu.Unlock()
		return nil, false
	}

	return item.Value, true
}

// 设置缓存项
func SetCache(key string, value interface{}, duration ...time.Duration) {
	var expiration time.Time
	if len(duration) > 0 {
		expiration = time.Now().Add(duration[0])
	} else {
		expiration = time.Now().Add(10 * 365 * 24 * time.Hour) // 默认 10 年
	}

	mu.Lock()
	defer mu.Unlock()

	if strings.HasPrefix(key, "subject:") {
		if elem, ok := cacheSubjectIndex[key]; ok {
			cacheSubjectOrder.MoveToBack(elem)
		} else {
			if cacheSubjectOrder.Len() >= config.MaxCacheSubjects {
				deleteOldestSubjectLocked()
			}
			elem := cacheSubjectOrder.PushBack(key)
			cacheSubjectIndex[key] = elem
		}
	}

	cacheItems[key] = CacheItem{
		Value:      value,
		Expiration: expiration,
	}
}

// 删除缓存项
func DeleteCache(key string) {
	mu.Lock()
	deleteLocked(key)
	mu.Unlock()
}

// 清理通用缓存
func ClearCommonCache(subjectType string) {
	mu.Lock()
	deleteLocked(fmt.Sprintf("home:%s", subjectType))
	deleteLocked(fmt.Sprintf("home_summary:%s", subjectType))
	deleteLocked(fmt.Sprintf("count:%s", subjectType))
	deleteLocked(fmt.Sprintf("user_rows:%s", subjectType))
	mu.Unlock()
}

// 清理个人统计单分类缓存
func ClearUserRowsCache(subjectType string) {
	DeleteCache(fmt.Sprintf("user_rows:%s", subjectType))
}

// 清理新增/更新/删除操作时该分类首页缓存
func ClearPageCache(subjectType string) {
	clearByPrefix(fmt.Sprintf("page:%s:", subjectType))
}

// 清理搜索缓存
func ClearSearchCache() {
	clearByPrefix("search:")
}

// 清理系列与标签索引缓存
func ClearTaxonomyCache() {
	DeleteCache("taxonomy:index")
}

func clearByPrefix(prefix string) {
	mu.Lock()
	for key := range cacheItems {
		if strings.HasPrefix(key, prefix) {
			deleteLocked(key)
		}
	}
	mu.Unlock()
}

func deleteLocked(key string) {
	delete(cacheItems, key)
	if elem, ok := cacheSubjectIndex[key]; ok {
		cacheSubjectOrder.Remove(elem)
		delete(cacheSubjectIndex, key)
	}
}

// 删除最早的 subject 缓存（调用方需持有 mu.Lock）
func deleteOldestSubjectLocked() {
	elem := cacheSubjectOrder.Front()
	if elem == nil {
		return
	}
	key := elem.Value.(string)
	cacheSubjectOrder.Remove(elem)
	delete(cacheSubjectIndex, key)
	delete(cacheItems, key)
}
