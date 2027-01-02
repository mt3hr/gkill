package reps

// idfContentPath は、rep のフォルダ contentDir にあるファイル targetFile の絶対パスを返す。
// targetFile が「../」などでフォルダの外を指すなら、空文字を返す（ファイルの場所が分からない記録として扱う）。
//
// ファイル名は要求や同期で入ってくるので、IDFKyou.ContentPath は必ずこの関数で組み立てること。
// filepath.Join で組み立てると、ZIP の中身・本文の検索・意味検索・MCP などから、フォルダの外のファイルを読めてしまう。
// documents/adr/0728-never-read-files-outside-the-rep-folder.md
func idfContentPath(contentDir string, targetFile string) string {
	contentPath, ok := SecureJoin(contentDir, targetFile)
	if !ok {
		return ""
	}
	return contentPath
}

// IsIDFFileNameInsideRep は、ファイル名が rep のフォルダの中を指しているかを返す。保存する前に確かめるために使う。
func IsIDFFileNameInsideRep(targetFile string) bool {
	return idfContentPath("rep", targetFile) != ""
}
