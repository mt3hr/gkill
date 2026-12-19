package skills

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// ignoredZipBaseNames は zip に紛れ込みやすい OS の管理ファイル。取り込まずに ignored として返す。
var ignoredZipBaseNames = map[string]bool{
	"Thumbs.db":   true,
	"desktop.ini": true,
}

// uploadedFile はアップロードされた1ファイル（スキル内パスへ正規化済み）。
// 中身は open で読む。zip の項目は保持せずに先頭から順に読み、md 単体は手元のバイト列を読む。
type uploadedFile struct {
	path     string
	open     func() (io.ReadCloser, error)
	revision string
}

// uploadedSkill はアップロードされたもの（zip か SKILL.md 単体）を検証して読み取った結果。
type uploadedSkill struct {
	name    string
	files   []*uploadedFile
	ignored []string
	// manifestOnly は SKILL.md 単体で渡されたことを表すフラグ。付属ファイルについて何も言っていないので、
	// 既存のスキルへは SKILL.md だけを差し替える（zip のように丸ごと置き換えると付属ファイルが消える）。
	manifestOnly bool
	// manifest は SKILL.md の全文。
	manifest []byte
}

// parseUpload はアップロードされたものを、拡張子ではなく中身で見分けて検証する。書き込みはしない。
//
// UTF-8 のテキストなら SKILL.md 単体、それ以外は zip として読む（zip はヘッダに NUL を含むので
// テキストとは判定されない）。
func parseUpload(data []byte) (*uploadedSkill, error) {
	if !IsText(data) {
		return parseUploadedZip(data)
	}
	manifest, err := ParseManifest(data, "")
	if err != nil {
		return nil, err
	}
	return &uploadedSkill{
		name: manifest.Name,
		files: []*uploadedFile{{
			path:     ManifestFileName,
			open:     func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(data)), nil },
			revision: RevisionOf(data),
		}},
		ignored:      []string{},
		manifestOnly: true,
		manifest:     data,
	}, nil
}

// zipItemEntry は検証の途中の zip の1項目。segments は "/" で割ったスキル内パス。
type zipItemEntry struct {
	segments []string
	zipEntry *zip.File
}

// isRootManifest はルート直下の SKILL.md か（Skill.md / skill.md のような綴りも対象にする）。
func (e zipItemEntry) isRootManifest() bool {
	return len(e.segments) == 1 && strings.EqualFold(e.segments[0], ManifestFileName)
}

// parseUploadedZip は zip の中身をスキルとして検証する。書き込みはしない。
//
// 中身がフォルダ1階層で包まれている（ダウンロードした zip をそのまま上げ直した等）なら、その1階層を取り除く。
// 包まずに直接詰めた zip もそのまま読む。どれを SKILL.md とみなすかは resolveZipManifest。
// OS の管理ファイルやドットで始まるものは無視し、規則に合わない名前・絶対パス・".."・
// シンボリックリンクは拒否する。展開後のサイズに上限は設けない（個人利用の方針。ADR-0634）。
func parseUploadedZip(zipBytes []byte) (*uploadedSkill, error) {
	reader, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return nil, detailError(ErrInvalidZip, fmt.Sprintf("the file is neither a zip archive nor UTF-8 text (SKILL.md): %v", err))
	}

	entries := []zipItemEntry{}
	ignored := []string{}
	rejected := []string{}
	for _, zipEntry := range reader.File {
		name := strings.ReplaceAll(zipEntry.Name, `\`, "/")
		if strings.HasSuffix(name, "/") {
			// フォルダの項目。フォルダは実体を持たないので読み飛ばす
			continue
		}
		if zipEntry.Mode()&fs.ModeSymlink != 0 {
			rejected = append(rejected, zipEntry.Name)
			continue
		}
		if strings.HasPrefix(name, "/") || (len(name) >= 2 && name[1] == ':') {
			rejected = append(rejected, zipEntry.Name)
			continue
		}
		// "./SKILL.md" のような「今のフォルダ」の要素は意味を持たないので除く（残すとドット始まりとして無視される）
		segments := slices.DeleteFunc(strings.Split(name, "/"), func(segment string) bool { return segment == "." })
		if len(segments) == 0 {
			rejected = append(rejected, zipEntry.Name)
			continue
		}
		isIgnored := false
		hasParentRef := false
		for _, segment := range segments {
			if segment == ".." {
				hasParentRef = true
			}
			if strings.HasPrefix(segment, ".") || segment == "__MACOSX" {
				isIgnored = true
			}
		}
		if hasParentRef {
			rejected = append(rejected, zipEntry.Name)
			continue
		}
		if isIgnored || ignoredZipBaseNames[segments[len(segments)-1]] {
			ignored = append(ignored, strings.Join(segments, "/"))
			continue
		}
		entries = append(entries, zipItemEntry{segments: segments, zipEntry: zipEntry})
	}
	if len(rejected) != 0 {
		return nil, detailError(ErrInvalidZip, "absolute paths, '..' and symbolic links are not allowed", rejected...)
	}
	if len(entries) == 0 {
		return nil, detailError(ErrInvalidZip, "the zip has no files")
	}

	// 包んでいるフォルダ1階層を取り除く。ルートに SKILL.md があれば取り除かない
	if !slices.ContainsFunc(entries, zipItemEntry.isRootManifest) {
		wrapper := entries[0].segments[0]
		allWrapped := true
		for _, e := range entries {
			if len(e.segments) < 2 || e.segments[0] != wrapper {
				allWrapped = false
				break
			}
		}
		if allWrapped {
			for i := range entries {
				entries[i].segments = entries[i].segments[1:]
			}
		}
	}

	if err := resolveZipManifest(entries); err != nil {
		return nil, err
	}

	skill := &uploadedSkill{ignored: ignored}
	paths := []string{}
	invalid := []string{}
	for _, e := range entries {
		filePath := strings.Join(e.segments, "/")
		if _, err := NormalizeFilePath(filePath); err != nil {
			invalid = append(invalid, filePath)
			continue
		}
		// "./a.md" と "a.md" のように、正規化すると同じになるものも重複
		if slices.Contains(paths, filePath) || findCaseConflict(paths, filePath) != "" {
			invalid = append(invalid, filePath)
			continue
		}
		if conflict := findFileDirConflict(paths, filePath); conflict != "" {
			invalid = append(invalid, filePath)
			continue
		}
		paths = append(paths, filePath)
		skill.files = append(skill.files, &uploadedFile{path: filePath, open: e.zipEntry.Open})
	}
	if len(invalid) != 0 {
		return nil, detailError(ErrInvalidZip, "file names must use only letters, digits, '.', '_' and '-', must not start with '.', and must be unique ignoring case", invalid...)
	}

	var manifestFile *uploadedFile
	for _, f := range skill.files {
		if f.path == ManifestFileName {
			manifestFile = f
		}
	}
	if manifestFile == nil {
		return nil, detailError(ErrInvalidZip, "SKILL.md is missing at the top level of the zip")
	}

	for _, f := range skill.files {
		if f == manifestFile {
			content, err := readUploadedFile(f.open)
			if err != nil {
				return nil, detailError(ErrInvalidZip, fmt.Sprintf("a file could not be read: %v", err), f.path)
			}
			manifest, err := ParseManifest(content, "")
			if err != nil {
				return nil, err
			}
			skill.name = manifest.Name
			skill.manifest = content
			f.revision = RevisionOf(content)
			continue
		}
		// SKILL.md 以外は中身を保持せずに先頭から順に読んで revision だけ求める（大きな添付でメモリを倍にしない）
		inspected, err := inspectUploadedFile(f.open)
		if err != nil {
			return nil, detailError(ErrInvalidZip, fmt.Sprintf("a file could not be read: %v", err), f.path)
		}
		f.revision = inspected.revision
	}
	slices.SortFunc(skill.files, func(a, b *uploadedFile) int { return strings.Compare(a.path, b.path) })
	slices.Sort(skill.ignored)
	return skill, nil
}

// resolveZipManifest は、ルート直下のどれが SKILL.md かを決めて綴りを ManifestFileName に揃える。
//
// SKILL.md（綴りの大文字小文字は問わない）があればそれ。無ければ、ルート直下の .md のうち
// frontmatter が正しいものがちょうど1つのときだけ、それを SKILL.md とみなす（weekly.md のまま詰めた zip）。
// 候補が2つ以上あるときは勝手に選ばない。1つも無ければ何もせず、呼び出し側が「SKILL.md が無い」で断る。
func resolveZipManifest(entries []zipItemEntry) error {
	named := []int{}
	for i, e := range entries {
		if e.isRootManifest() {
			named = append(named, i)
		}
	}
	if len(named) == 0 {
		for i, e := range entries {
			if len(e.segments) != 1 || !strings.EqualFold(path.Ext(e.segments[0]), ".md") {
				continue
			}
			content, err := readUploadedFile(e.zipEntry.Open)
			if err != nil {
				return detailError(ErrInvalidZip, fmt.Sprintf("a file could not be read: %v", err), e.segments[0])
			}
			if _, err := ParseManifest(content, ""); err == nil {
				named = append(named, i)
			}
		}
	}
	switch len(named) {
	case 0:
		return nil
	case 1:
		entries[named[0]].segments = []string{ManifestFileName}
		return nil
	}
	candidates := []string{}
	for _, i := range named {
		candidates = append(candidates, entries[i].segments[0])
	}
	return detailError(ErrInvalidZip, "more than one file at the top level could be SKILL.md", candidates...)
}

// readUploadedFile は1ファイルを読み出す。zip の宣言サイズや CRC の食い違いは archive/zip がエラーにする。
func readUploadedFile(open func() (io.ReadCloser, error)) ([]byte, error) {
	reader, err := open()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	return io.ReadAll(reader)
}

// inspectUploadedFile は1ファイルを先頭から順に読んで revision とテキスト判定を求める。
func inspectUploadedFile(open func() (io.ReadCloser, error)) (inspection, error) {
	reader, err := open()
	if err != nil {
		return inspection{}, err
	}
	defer reader.Close()
	return inspectReader(reader)
}

// writeSkillZip は files（スキル内パス → 中身の読み出し関数）を、スキル名のフォルダ1階層で包んだ zip にする。
// アップロードはこの1階層を取り除くので、ダウンロードした zip をそのまま上げ直せる。
func writeSkillZip(name string, files []zipSource) ([]byte, error) {
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	for _, file := range files {
		header := &zip.FileHeader{
			Name:     name + "/" + file.path,
			Method:   zip.Deflate,
			Modified: file.modTime,
		}
		entryWriter, err := writer.CreateHeader(header)
		if err != nil {
			return nil, fmt.Errorf("error at create zip entry %s: %w", file.path, err)
		}
		if err := file.copyTo(entryWriter); err != nil {
			return nil, fmt.Errorf("error at write zip entry %s: %w", file.path, err)
		}
	}
	if err := writer.Close(); err != nil {
		return nil, fmt.Errorf("error at close skill zip: %w", err)
	}
	return buf.Bytes(), nil
}
