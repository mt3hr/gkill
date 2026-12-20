package semantic_search

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/mt3hr/gkill/src/server/gkill/semantic"
)

// 利用者や AI が概念に付けた名前。
//
// 記録やタグには書かず、概念の分類と同じフォルダーの names.json に置く（キャッシュを消すと、名前も無くなる）。
// 付けたときの概念の向きも残しておき、作り直しを重ねて中身が変わった概念からは、古い名前を外す。

const (
	customNamesFileName = "names.json"
	// MaxClusterNameRunes は、付けられる名前の長さ
	MaxClusterNameRunes = 30
	// minNamedSimilarity より向きが変わった概念からは、付けた名前を外す
	minNamedSimilarity = 0.8
)

type customName struct {
	Name string `json:"name"`
	// Center と ModelVersion は、付けたときの概念の向きと、それを計算したモデル
	Center       []float32 `json:"center"`
	ModelVersion string    `json:"model_version"`
	NamedAt      time.Time `json:"named_at"`
}

type customNameFile struct {
	stamp fileStamp
	names map[string]customName
}

// readCustomNames は ID → 付けた名前。壊れていれば、付けていないものとして扱う。s.mu を持った状態で呼ぶ。
// 返した map は書き換えない（一覧を作っているあいだも読まれる）。
func (s *userState) readCustomNames() (map[string]customName, error) {
	path := filepath.Join(s.dir, customNamesFileName)
	stamp := stampOf(path)
	if s.customNames.names != nil && s.customNames.stamp == stamp {
		return s.customNames.names, nil
	}
	names := map[string]customName{}
	content, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("error at read names of semantic clusters: %w", err)
	}
	if err == nil && json.Unmarshal(content, &names) != nil {
		names = map[string]customName{}
	}
	s.customNames = customNameFile{stamp: stamp, names: names}
	return names, nil
}

func (s *userState) writeCustomNames(names map[string]customName) error {
	content, err := json.Marshal(names)
	if err != nil {
		return fmt.Errorf("error at encode names of semantic clusters: %w", err)
	}
	path := filepath.Join(s.dir, customNamesFileName)
	if err := replaceFile(path, content); err != nil {
		return err
	}
	s.customNames = customNameFile{stamp: stampOf(path), names: names}
	return nil
}

// centerForName は、名前を付けたときと比べるための向きと、それを計算したモデル。
func (s *clusterSet) centerForName(node int32) ([]float32, string) {
	if s.meta.Nodes[node].IsImage {
		return s.imageCenterOf(node), s.meta.ImageModelVersion
	}
	return s.textCenterOf(node), s.meta.ModelVersion
}

// dropStaleCustomNames は、無くなった概念と、中身の変わった概念の名前を外す。s.mu を持った状態で呼ぶ。
func (s *userState) dropStaleCustomNames(set *clusterSet) error {
	before, err := s.readCustomNames()
	if err != nil {
		return err
	}
	names := maps.Clone(before)
	maps.DeleteFunc(names, func(id string, name customName) bool {
		node, exist := set.numbers[id]
		if !exist {
			return true
		}
		center, modelVersion := set.centerForName(node)
		// モデルが変わると向きは比べられない。ID を引き継いでいるので、中身は半分以上が同じ
		return modelVersion == name.ModelVersion && len(center) == len(name.Center) && semantic.Dot(center, name.Center) < minNamedSimilarity
	})
	set.customNames = names
	if len(names) == len(before) {
		return nil
	}
	return s.writeCustomNames(names)
}

var (
	// ErrInvalidClusterName は、付けられない名前を表す。
	ErrInvalidClusterName = errors.New("invalid semantic cluster name")
	// ErrClusterNotFound は、概念が今の分類に無いことを表す。
	ErrClusterNotFound = errors.New("semantic cluster not found")
)

// RenameCluster は概念に名前を付ける。name が空なら、付けた名前を外して自動の名前に戻す。
func RenameCluster(ctx context.Context, userID string, clusterID string, name string) error {
	if !IsEnabled() {
		return ErrDisabled
	}
	name = strings.TrimSpace(name)
	if utf8.RuneCountInString(name) > MaxClusterNameRunes || !utf8.ValidString(name) || strings.ContainsFunc(name, unicode.IsControl) {
		return fmt.Errorf("%w: up to %d characters in one line", ErrInvalidClusterName, MaxClusterNameRunes)
	}
	if err := checkClusterID(clusterID); err != nil {
		return err
	}
	state, err := stateOfUser(userID)
	if err != nil {
		return err
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	set, err := state.openClusters(ctx)
	if err != nil {
		return err
	}
	if set == nil {
		return ErrClusterNotFound
	}
	node, exist := set.numbers[clusterID]
	if !exist {
		return ErrClusterNotFound
	}
	names := maps.Clone(set.customNames)
	if name == "" {
		delete(names, clusterID)
	} else {
		center, modelVersion := set.centerForName(node)
		names[clusterID] = customName{Name: name, Center: center, ModelVersion: modelVersion, NamedAt: time.Now()}
	}
	set.customNames = names
	return state.writeCustomNames(names)
}
