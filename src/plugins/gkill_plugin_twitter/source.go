package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// 取り込み元は X の「データのアーカイブ」の ZIP そのもの。**展開済みのフォルダは読まない**（ADR-0310）。

// parseSourcePatterns は設定値をパターンのリストにする。空ならデフォルトのフォルダと、プラグインフォルダ自身を見る。
func parseSourcePatterns(value any, pluginDir string) []string {
	return sdk.ParseSourcePatterns(value, append(defaultSourceDirs(), pluginDir)...)
}

// dataFilePattern は読む data/*.js。大きいと -part1、-part2 … に分かれる。tweet.js は 2022 年ごろまでの名前。
//
// **ここに無いファイルは開かない。** 同じ ZIP にメールアドレス・電話番号・IP の履歴・広告の記録が入っている。
var dataFilePattern = regexp.MustCompile(`^(account|manifest|tweets?|note-tweet|like|grok-chat-item|direct-messages|direct-messages-group)(?:-part\d+)?\.js$`)

// mediaDirKinds は写真・動画のフォルダと、付いている記録の種類。
var mediaDirKinds = map[string]string{
	"tweets_media":                kindTweet,
	"tweet_media":                 kindTweet,
	"grok_chat_media":             kindGrok,
	"direct_messages_media":       kindDM,
	"direct_messages_group_media": kindDM,
}

// dataFileOf はエントリが data/*.js なら種類の名前を返す（"-part1" を除いたもの）。
func dataFileOf(entryName string) (string, bool) {
	if path.Base(path.Dir(entryName)) != "data" {
		return "", false
	}
	match := dataFilePattern.FindStringSubmatch(path.Base(entryName))
	if match == nil {
		return "", false
	}
	return match[1], true
}

// mediaKindOf はエントリが写真・動画なら、付いている記録の種類を返す。
func mediaKindOf(entryName string) (string, bool) {
	dir := path.Dir(entryName)
	if path.Base(path.Dir(dir)) != "data" {
		return "", false
	}
	kind, ok := mediaDirKinds[path.Base(dir)]
	return kind, ok
}

// kindOfDataFile は data/*.js の名前から、できる記録の種類を返す。記録にならないもの（account など）は空。
func kindOfDataFile(name string) string {
	switch name {
	case "tweet", "tweets", "note-tweet":
		return kindTweet
	case "like":
		return kindLike
	case "grok-chat-item":
		return kindGrok
	case "direct-messages", "direct-messages-group":
		return kindDM
	}
	return ""
}

// acceptEntry は設定で取り込む種類のエントリだけを通す関数を作る。オフの種類は開きもしない。
func acceptEntry(config pluginConfig) func(string) bool {
	return func(entryName string) bool {
		if name, ok := dataFileOf(entryName); ok {
			kind := kindOfDataFile(name)
			return kind == "" || config.includes(kind)
		}
		kind, ok := mediaKindOf(entryName)
		return ok && config.includes(kind)
	}
}

// relevantProblems は設定画面に出す問題だけを残す。
//
//   - missing_pattern は設定画面が展開結果から直接出しているので二重になる
//   - extracted_folder はプラグインフォルダ自身なら除外する（manifest.json / config.json が必ずあり、毎回立つ）
//   - mixed_exports は除外する。書き出しを同じフォルダに並べるのは普通の置き方で、
//     同じ記録は新しい書き出しのほうを採るので、知らせても利用者がすることは無い
func relevantProblems(problems []sdk.SourceProblem, pluginDir string) []sdk.SourceProblem {
	ownDir := ""
	if pluginDir != "" {
		if abs, err := filepath.Abs(pluginDir); err == nil {
			ownDir = abs
		}
	}
	kept := make([]sdk.SourceProblem, 0, len(problems))
	for _, problem := range problems {
		switch problem.Kind {
		case sdk.ProblemMissingPattern, sdk.ProblemMixedExports:
			continue
		case sdk.ProblemExtractedFolder:
			if ownDir != "" && strings.EqualFold(filepath.Clean(problem.Path), ownDir) {
				continue
			}
		}
		kept = append(kept, problem)
	}
	return kept
}

// sourceSignature は全エントリの Path:CRC32:Size と、取り込む種類から作る署名。
// どれか1つでも変わればキャッシュを作り直す。更新時刻は使わない（ADR-0303）。
// 写真・動画のエントリも入る（数が多いので、連結したものではなくハッシュを残す）。
func sourceSignature(config pluginConfig, entries []sdk.SourceEntry) string {
	lines := make([]string, 0, len(entries)+1)
	for _, entry := range entries {
		lines = append(lines, entry.Path+":"+strconv.FormatUint(uint64(entry.CRC32), 16)+":"+strconv.FormatInt(entry.Size, 10))
	}
	slices.Sort(lines)
	for _, kind := range []string{kindTweet, kindLike, kindGrok, kindDM} {
		lines = append(lines, fmt.Sprintf("%s=%t", kind, config.includes(kind)))
	}
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	return hex.EncodeToString(sum[:])
}

// readMedia は ZIP の中の写真を1枚読む。limit を超えるものはエラーにする。
//
// ZIP は開いたままにしない（Windows では、開いている間は利用者が ZIP を差し替えられない）。
func readMedia(media mediaFile, limit int64) ([]byte, error) {
	reader, err := zip.OpenReader(media.Archive)
	if err != nil {
		return nil, fmt.Errorf("error at open zip: %w", err)
	}
	defer func() { _ = reader.Close() }()
	for _, file := range reader.File {
		if sdk.DecodeZipEntryName(file) != media.Entry {
			continue
		}
		body, err := file.Open()
		if err != nil {
			return nil, fmt.Errorf("error at open zip entry: %w", err)
		}
		defer func() { _ = body.Close() }()
		return sdk.ReadAllLimited(body, limit)
	}
	return nil, fmt.Errorf("zip entry is not found")
}
