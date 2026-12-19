package configview

import (
	"encoding/json"
	"fmt"
	"html"
	"regexp"
	"strings"

	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// FieldKind は編集フォームの欄の種類。ゼロ値は複数行（source_dirs が常にこれなので）。
type FieldKind int

const (
	// FieldTextarea は複数行のテキスト（1行に1つ書く指定・一覧）。
	FieldTextarea FieldKind = iota
	// FieldText は1行のテキスト（タイムゾーン・数値）。
	FieldText
	// FieldCheckbox は真偽値。保存時は '1'（on）か ''（off）で送る（PostConfig は value == "1" で読む）。
	FieldCheckbox
	// FieldSelect は選択肢から1つ（言語）。保存時は選んだ Option の Value を送る。
	FieldSelect
)

// Option は FieldSelect の選択肢1つ。
type Option struct {
	// Value は保存する値。
	Value string
	// Label は表示する文（プレーンテキスト）。
	Label string
}

// Form は編集フォーム。保存ボタンと、親（設定ダイアログ）へ保存を依頼するスクリプトを付けて描く。
//
// iframe は allow-same-origin なしで動くため自力では API を呼び出せない。保存は gkill 本体の設定ダイアログが
// postMessage を受けて代わりに行う（use-plugin-config-dialog.ts）。
//
//	iframe → 親 : { gkill_plugin_config: { <Key>: <値>, ... } }
//	親 → iframe : { gkill_plugin_config_result: { ok, error } }
//
// 値は全部文字列で送る（親も文字列しか受け付けない）。欄の要素 id は gkill_<Key>。
type Form struct {
	// Title は見出し。空なら「設定」。
	Title string
	// Intro は見出しの下の文（Prose 記法）。
	Intro string
	// Fields は欄。上から順に描く。
	Fields []Field
}

// Field は編集フォームの欄1つ。
type Field struct {
	// Key は config.json のキー（snake_case）。postMessage のキーと要素 id（gkill_<Key>）になる。
	// 英小文字で始まり英小文字・数字・_ だけ（validFieldKey）。外れた欄は描かずに警告を出す。
	Key string
	// Label は欄の上の説明（Prose 記法）。チェックボックスでは右側の文。
	Label string
	// Kind は欄の種類。
	Kind FieldKind
	// Value は現在値（Textarea / Text）。
	Value string
	// Checked は現在値（Checkbox）。
	Checked bool
	// Rows は Textarea の行数。0 なら 4。
	Rows int
	// Options は Select の選択肢。Value と一致するものを選んだ状態で出す。
	Options []Option
}

// LanguageField は表示言語を選ぶ欄。configured は config.json に書かれた言語（sdk.ConfiguredLanguage。"" は OS に合わせる）。
// 保存すると config.json の "language" になる（PostConfig は sdk.LanguageFromForm で読む）。
func LanguageField(lang string, configured string) Field {
	options := []Option{{Value: "", Label: sdk.T(lang, "CONFIGVIEW_LANGUAGE_AUTO", "language", sdk.LanguageName(sdk.OSLanguage()))}}
	for _, code := range sdk.SupportedLanguages {
		options = append(options, Option{Value: code, Label: sdk.LanguageName(code)})
	}
	return Field{
		Key:     sdk.ConfigKeyLanguage,
		Label:   sdk.T(lang, "CONFIGVIEW_LANGUAGE_LABEL"),
		Kind:    FieldSelect,
		Value:   configured,
		Options: options,
	}
}

// ArchiveSourcesField は「取り込み元のログを、このプラグインのフォルダにも保管する」のチェックボックス（ADR-0324）。
// 保存すると config.json の "archive_sources" になる（PostConfig は sdk.ArchiveSourcesFromForm で読む）。
func ArchiveSourcesField(lang string, checked bool) Field {
	return Field{
		Key:     sdk.ConfigKeyArchiveSources,
		Label:   sdk.T(lang, "CONFIGVIEW_ARCHIVE_SOURCES_LABEL", "dir", sdk.SourceArchiveDirName),
		Kind:    FieldCheckbox,
		Checked: checked,
	}
}

// ArchiveRows は保管の状況（保管先・コピーの数・元が消えてコピーから読んでいる数）の統計行。
// 値はキャッシュに残した前回の構築の結果を渡す（設定画面ではファイルをスキャンしない）。
func ArchiveRows(lang string, pluginDir string, archived int, substituted int) []Row {
	return []Row{
		{Label: sdk.T(lang, "CONFIGVIEW_ARCHIVE_DIR"), Value: sdk.SourceArchiveDir(pluginDir), Code: true},
		{Label: sdk.T(lang, "CONFIGVIEW_ARCHIVE_FILES"), Value: Count(archived)},
		{Label: sdk.T(lang, "CONFIGVIEW_ARCHIVE_SUBSTITUTED"), Value: Count(substituted)},
	}
}

// ArchiveErrorNotice は前回の構築でコピーできなかったファイルの警告（無ければ出さない）。
func ArchiveErrorNotice(lang string, text string) Notice {
	return ErrorNotice(sdk.T(lang, "CONFIGVIEW_ARCHIVE_ERROR"), text)
}

// validFieldKey は Key の形。JS の識別子・HTML の id・JSON のキーのどれとしても安全な範囲。
var validFieldKey = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// jsReservedWords は var 名にできない語。Key の camelCase がこれに当たると "Field" を後ろに付ける。
// 名前が衝突したまま出すとスクリプト全体が構文エラーで動かなくなり、保存ボタンが何もしなくなる（エラーも出ない）。
var jsReservedWords = map[string]bool{
	"break": true, "case": true, "catch": true, "class": true, "const": true, "continue": true,
	"debugger": true, "default": true, "delete": true, "do": true, "else": true, "enum": true,
	"export": true, "extends": true, "false": true, "finally": true, "for": true, "function": true,
	"if": true, "import": true, "in": true, "instanceof": true, "new": true, "null": true,
	"return": true, "super": true, "switch": true, "this": true, "throw": true, "true": true,
	"try": true, "typeof": true, "var": true, "void": true, "while": true, "with": true, "yield": true,
	"let": true, "static": true, "await": true,
	// スクリプト内で使っている名前
	"btn": true, "out": true, "e": true, "r": true, "parent": true, "window": true, "document": true,
}

// jsVar は Key から保存スクリプトの var 名を作る（secondary_data_sources → secondaryDataSources）。
func jsVar(key string) string {
	var sb strings.Builder
	upper := false
	for _, r := range key {
		if r == '_' {
			upper = true
			continue
		}
		if upper {
			sb.WriteString(strings.ToUpper(string(r)))
			upper = false
		} else {
			sb.WriteRune(r)
		}
	}
	name := sb.String()
	if name == "" || jsReservedWords[name] {
		name += "Field"
	}
	return name
}

// fieldID は欄の要素 id。
func fieldID(key string) string {
	return "gkill_" + key
}

// renderForm は編集フォームと保存スクリプトを描く。
func renderForm(sb *strings.Builder, lang string, f *Form) {
	if f == nil || len(f.Fields) == 0 {
		return
	}
	var fields []Field
	for _, fd := range f.Fields {
		if !validFieldKey.MatchString(fd.Key) {
			// 何も言わずに除外すると「設定したつもりの値が保存されない」になるので、画面に出す
			sb.WriteString(`<div class="warn"><p>` + html.EscapeString(sdk.T(lang, "CONFIGVIEW_FORM_INVALID_KEY")) + ` <code>` +
				html.EscapeString(fd.Key) + `</code></p></div>`)
			continue
		}
		fields = append(fields, fd)
	}
	if len(fields) == 0 {
		return
	}

	title := f.Title
	if title == "" {
		title = sdk.T(lang, "CONFIGVIEW_FORM_TITLE")
	}
	sb.WriteString(`<h3>` + html.EscapeString(title) + `</h3>`)
	if f.Intro != "" {
		sb.WriteString(`<p>` + Prose(f.Intro) + `</p>`)
	}
	for _, fd := range fields {
		id := fieldID(fd.Key)
		switch fd.Kind {
		case FieldCheckbox:
			checked := ""
			if fd.Checked {
				checked = " checked"
			}
			fmt.Fprintf(sb, `<label><input type="checkbox" id="%s"%s> %s</label>`, id, checked, Prose(fd.Label))
		case FieldSelect:
			if fd.Label != "" {
				fmt.Fprintf(sb, `<label for="%s">%s</label>`, id, Prose(fd.Label))
			}
			fmt.Fprintf(sb, `<select id="%s">`, id)
			for _, option := range fd.Options {
				selected := ""
				if option.Value == fd.Value {
					selected = " selected"
				}
				fmt.Fprintf(sb, `<option value="%s"%s>%s</option>`, html.EscapeString(option.Value), selected, html.EscapeString(option.Label))
			}
			sb.WriteString(`</select>`)
		case FieldText:
			if fd.Label != "" {
				fmt.Fprintf(sb, `<label for="%s">%s</label>`, id, Prose(fd.Label))
			}
			fmt.Fprintf(sb, `<input type="text" id="%s" value="%s">`, id, html.EscapeString(fd.Value))
		default:
			rows := fd.Rows
			if rows <= 0 {
				rows = 4
			}
			if fd.Label != "" {
				fmt.Fprintf(sb, `<label for="%s">%s</label>`, id, Prose(fd.Label))
			}
			fmt.Fprintf(sb, `<textarea id="%s" rows="%d" spellcheck="false">%s</textarea>`, id, rows, html.EscapeString(fd.Value))
		}
	}
	sb.WriteString(`<p><button type="button" id="gkill_save">` + html.EscapeString(sdk.T(lang, "CONFIGVIEW_FORM_SAVE")) + `</button><span id="gkill_save_result"></span></p>`)
	sb.WriteString(saveScript(lang, fields))
}

// saveScript は設定ダイアログ（親）へ保存を依頼するスクリプト。欄の値を Key ごとに集めて1つの postMessage に載せる。
func saveScript(lang string, fields []Field) string {
	var sb strings.Builder
	sb.WriteString("<script>\n(function () {\n")
	for _, fd := range fields {
		fmt.Fprintf(&sb, "  var %s = document.getElementById('%s');\n", jsVar(fd.Key), fieldID(fd.Key))
	}
	sb.WriteString("  var btn = document.getElementById('gkill_save');\n")
	sb.WriteString("  var out = document.getElementById('gkill_save_result');\n")
	sb.WriteString("  if (!btn || !out) { return; }\n")
	sb.WriteString("  btn.addEventListener('click', function () {\n")
	sb.WriteString("    btn.disabled = true;\n")
	fmt.Fprintf(&sb, "    out.textContent = %s;\n", jsString(sdk.T(lang, "CONFIGVIEW_FORM_SAVING")))
	sb.WriteString("    parent.postMessage({ gkill_plugin_config: {\n")
	for i, fd := range fields {
		v := jsVar(fd.Key)
		if fd.Kind == FieldCheckbox {
			fmt.Fprintf(&sb, "      %s: (%s && %s.checked) ? '1' : ''", fd.Key, v, v)
		} else {
			fmt.Fprintf(&sb, "      %s: %s ? %s.value : ''", fd.Key, v, v)
		}
		if i < len(fields)-1 {
			sb.WriteString(",")
		}
		sb.WriteString("\n")
	}
	sb.WriteString("    } }, '*');\n")
	sb.WriteString("  });\n")
	sb.WriteString("  window.addEventListener('message', function (e) {\n")
	sb.WriteString("    var r = e.data && e.data.gkill_plugin_config_result;\n")
	sb.WriteString("    if (!r) { return; }\n")
	sb.WriteString("    btn.disabled = false;\n")
	fmt.Fprintf(&sb, "    out.textContent = r.ok ? %s : (%s + (r.error || ''));\n",
		jsString(sdk.T(lang, "CONFIGVIEW_FORM_SAVED")), jsString(sdk.T(lang, "CONFIGVIEW_FORM_SAVE_FAILED")+" "))
	sb.WriteString("  });\n")
	sb.WriteString("})();\n</script>")
	return sb.String()
}

// jsString は文字列を <script> の中に置ける JS の文字列リテラルにする。
// JSON の引用符で囲むだけで足りるが、"</script>" で閉じられないよう < > & も \u でエスケープする（encoding/json のデフォルトがそう）。
func jsString(value string) string {
	data, err := json.Marshal(value)
	if err != nil {
		return "''"
	}
	return string(data)
}
