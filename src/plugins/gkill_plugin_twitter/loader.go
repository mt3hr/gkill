package main

import (
	"bufio"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// errNotTwitter は、名前は合うが X の書き出しではないファイル。エラーにせず読み飛ばす
// （data/manifest.js のような名前は、ほかの ZIP にもありうる）。
var errNotTwitter = errors.New("not a twitter archive file")

// archive は1つの ZIP から取り出したもの。
type archive struct {
	path      string
	generated time.Time
	account   accountRecord
	data      map[string][]sdk.SourceEntry
	// media は種類ごとの「ID → 写真・動画」。ファイル名は "<ツイートや発言の ID>-<名前>"。
	media map[string]map[string][]mediaFile
}

// loadResult は取り込みの結果。
type loadResult struct {
	records []record
	// undatedLikes は投稿の日時が分からず、置く場所が無い「いいね」の数。
	undatedLikes int
}

// groupArchives はエントリを ZIP ごとにまとめ、書き出しの古い順に並べる。
// 同じ記録は後から入れたほうが残るので、新しい書き出しの値になる。
func groupArchives(lang string, entries []sdk.SourceEntry) ([]*archive, error) {
	byPath := map[string]*archive{}
	for _, entry := range entries {
		a, ok := byPath[entry.ArchivePath]
		if !ok {
			a = &archive{path: entry.ArchivePath, data: map[string][]sdk.SourceEntry{}, media: map[string]map[string][]mediaFile{}}
			byPath[entry.ArchivePath] = a
		}
		if name, ok := dataFileOf(entry.EntryName); ok {
			a.data[name] = append(a.data[name], entry)
			if mtime := time.Unix(entry.MtimeUnix, 0); mtime.After(a.generated) {
				a.generated = mtime
			}
			continue
		}
		kind, ok := mediaKindOf(entry.EntryName)
		if !ok {
			continue
		}
		id, _, found := strings.Cut(entry.Name, "-")
		if !found {
			id = strings.TrimSuffix(entry.Name, path.Ext(entry.Name))
		}
		if a.media[kind] == nil {
			a.media[kind] = map[string][]mediaFile{}
		}
		a.media[kind][id] = append(a.media[kind][id], mediaFile{Archive: entry.ArchivePath, Entry: entry.EntryName, Size: entry.Size})
	}

	archives := make([]*archive, 0, len(byPath))
	for _, a := range byPath {
		if err := a.readHeader(lang); err != nil {
			return nil, err
		}
		archives = append(archives, a)
	}
	slices.SortFunc(archives, func(a, b *archive) int {
		return cmp.Or(a.generated.Compare(b.generated), strings.Compare(a.path, b.path))
	})
	fillMissingAccounts(archives)
	return archives, nil
}

// fillMissingAccounts は、account.js が無い ZIP（複数に分かれた書き出しの2つ目以降）に、
// 同じフォルダの ZIP のアカウントを当てはめる。だれの書き出しかは Kyou ID の材料なので、空のままにしない。
func fillMissingAccounts(archives []*archive) {
	accounts := map[string]accountRecord{}
	for _, a := range archives {
		if a.account.Account.AccountID != "" {
			accounts[filepath.Dir(a.path)] = a.account
		}
	}
	for _, a := range archives {
		if a.account.Account.AccountID == "" {
			a.account = accounts[filepath.Dir(a.path)]
		}
	}
}

// readHeader は書き出した日時と、だれの書き出しかを読む。
func (a *archive) readHeader(lang string) error {
	for _, entry := range a.data["manifest"] {
		var manifest archiveManifest
		if err := readObject(entry, &manifest); err != nil {
			if errors.Is(err, errNotTwitter) {
				continue
			}
			return readError(lang, entry, err)
		}
		if generated, err := time.Parse(time.RFC3339, manifest.ArchiveInfo.GenerationDate); err == nil {
			a.generated = generated
		}
	}
	return readArray(lang, a.data["account"], func(account accountRecord) { a.account = account })
}

// loadRecords は全部の ZIP から記録を作る。同じ ID の記録は新しい書き出しのほうが残る。
func loadRecords(lang string, config pluginConfig, archives []*archive) (loadResult, error) {
	byID := map[string]record{}
	undated := map[string]bool{}
	add := func(r record) { byID[r.ID] = r }

	for _, a := range archives {
		if err := a.loadTweets(lang, add); err != nil {
			return loadResult{}, err
		}
		if config.includes(kindLike) {
			if err := a.loadLikes(lang, add, func(id string) { undated[id] = true }); err != nil {
				return loadResult{}, err
			}
		}
		if config.includes(kindGrok) {
			if err := a.loadGrok(lang, add); err != nil {
				return loadResult{}, err
			}
		}
		if config.includes(kindDM) {
			if err := a.loadDMs(lang, add); err != nil {
				return loadResult{}, err
			}
		}
	}

	result := loadResult{records: make([]record, 0, len(byID)), undatedLikes: len(undated)}
	for _, r := range byID {
		result.records = append(result.records, r)
	}
	// 取り込みの順を毎回同じにする（途中で終了しても、同じところまで入っている）
	slices.SortFunc(result.records, func(x, y record) int {
		return cmp.Or(cmp.Compare(y.RelatedUnix, x.RelatedUnix), strings.Compare(x.ID, y.ID))
	})
	return result, nil
}

func (a *archive) loadTweets(lang string, add func(record)) error {
	var notes []noteTweetRecord
	if err := readArray(lang, a.data["note-tweet"], func(note noteTweetRecord) { notes = append(notes, note) }); err != nil {
		return err
	}
	account := a.account.Account
	sender := strings.TrimSpace(account.DisplayName)
	if account.Username != "" {
		sender = strings.TrimSpace(sender + " @" + account.Username)
	}
	return readArray(lang, append(slices.Clone(a.data["tweets"]), a.data["tweet"]...), func(t tweetRecord) {
		tweet := t.Tweet
		created, ok := parseTime(tweet.CreatedAt)
		if !ok {
			created, ok = tweetTime(tweet.ID)
		}
		if tweet.ID == "" || !ok {
			return
		}
		details := recordDetails{
			Sender:    sender,
			IsRetweet: strings.HasPrefix(tweet.FullText, "RT @"),
			IsReply:   tweet.InReplyToStatusID != "" || tweet.InReplyToName != "",
			ReplyTo:   tweet.InReplyToName,
			Retweets:  int(tweet.RetweetCount),
			Likes:     int(tweet.FavoriteCount),
			Sensitive: tweet.PossiblySensitive,
			Media:     a.mediaOf(kindTweet, tweet.ID),
		}
		add(record{
			ID: kyouIDOf(kindTweet, account.AccountID, tweet.ID), Kind: kindTweet, RelatedUnix: created.Unix(),
			Text: fullTextOf(tweet.FullText, created, tweet.Entities, tweet.ExtendedEntities, notes),
			URL:  statusURL(tweet.ID), Extra: sender, Details: details,
		})
	})
}

func (a *archive) loadLikes(lang string, add func(record), undated func(id string)) error {
	return readArray(lang, a.data["like"], func(l likeRecord) {
		id := l.Like.TweetID
		if id == "" {
			return
		}
		kyouID := kyouIDOf(kindLike, a.account.Account.AccountID, id)
		posted, ok := tweetTime(id)
		if !ok {
			undated(kyouID)
			return
		}
		add(record{
			ID: kyouID, Kind: kindLike, RelatedUnix: posted.Unix(),
			Text: strings.TrimSpace(html.UnescapeString(l.Like.FullText)), URL: statusURL(id),
		})
	})
}

func (a *archive) loadGrok(lang string, add func(record)) error {
	type message struct {
		grokRecord
		at time.Time
	}
	chats := map[string][]message{}
	if err := readArray(lang, a.data["grok-chat-item"], func(g grokRecord) {
		if at, ok := parseTime(g.Item.CreatedAt); ok {
			chats[g.Item.ChatID] = append(chats[g.Item.ChatID], message{g, at})
		}
	}); err != nil {
		return err
	}
	for chatID, messages := range chats {
		slices.SortStableFunc(messages, func(x, y message) int { return x.at.Compare(y.at) })
		title := ""
		for _, m := range messages {
			if m.isMine() && strings.TrimSpace(m.Item.Message) != "" {
				title = firstLine(m.Item.Message, maxTitleRunes)
				break
			}
		}
		// gkill は関連時刻の秒で並べ、同じ秒なら ID の順になる。質問と返事が同じ秒だと上下が入れ替わりうるので、
		// 後の発言を1秒ずつ遅らせる。ID は元の時刻から作るので動かない。
		previous := int64(0)
		ordinals := map[string]int{}
		for _, m := range messages {
			unix := max(m.at.Unix(), previous+1)
			previous = unix
			seed := m.Item.CreatedAt + "\n" + m.Item.Sender.Name
			ordinal := ordinals[seed]
			ordinals[seed]++

			details := recordDetails{Mine: m.isMine(), ConvTitle: title}
			for _, attachment := range m.Item.Attachments {
				if media := a.mediaOf(kindGrok, attachment.MediaID); len(media) != 0 {
					details.Media = append(details.Media, media...)
				} else if attachment.FileName != "" {
					details.Files = append(details.Files, attachment.FileName)
				}
			}
			add(record{
				ID:   kyouIDOf(kindGrok, a.account.Account.AccountID, chatID, seed, strconv.Itoa(ordinal)),
				Kind: kindGrok, RelatedUnix: unix, Text: strings.TrimSpace(m.Item.Message), Extra: title, Details: details,
			})
		}
	}
	return nil
}

func (g grokRecord) isMine() bool { return strings.EqualFold(g.Item.Sender.Name, "user") }

func (a *archive) loadDMs(lang string, add func(record)) error {
	me := a.account.Account.AccountID
	load := func(name string, group bool) error {
		return readArray(lang, a.data[name], func(d dmRecord) {
			conversation := d.Conversation
			for _, event := range conversation.Messages {
				message := event.Create
				if message == nil || message.ID == "" {
					continue
				}
				at, ok := parseTime(message.CreatedAt)
				if !ok {
					if at, ok = tweetTime(message.ID); !ok {
						continue
					}
				}
				details := recordDetails{Mine: me != "" && message.SenderID == me, Group: group, Media: a.mediaOf(kindDM, message.ID)}
				if !details.Mine {
					details.Sender = message.SenderID
				}
				if !group {
					details.Peer = peerOf(conversation.ID, me)
				}
				if len(details.Media) == 0 {
					for _, mediaURL := range message.MediaURLs {
						details.Files = append(details.Files, path.Base(mediaURL))
					}
				}
				text := html.UnescapeString(message.Text)
				for _, u := range message.URLs {
					text = replaceURL(text, u.URL, u.Expanded)
				}
				add(record{
					ID: kyouIDOf(kindDM, me, message.ID), Kind: kindDM, RelatedUnix: at.Unix(),
					Text: strings.TrimSpace(text), Extra: details.Peer + "\n" + details.Sender, Details: details,
				})
			}
		})
	}
	return errors.Join(load("direct-messages", false), load("direct-messages-group", true))
}

// peerOf は2人の DM の会話 ID（"<ID>-<ID>"）から、相手の ID を返す。
func peerOf(conversationID, me string) string {
	first, second, ok := strings.Cut(conversationID, "-")
	if !ok || first != me {
		return first
	}
	return second
}

func (a *archive) mediaOf(kind, id string) []mediaFile {
	media := slices.Clone(a.media[kind][id])
	slices.SortFunc(media, func(x, y mediaFile) int { return strings.Compare(x.Entry, y.Entry) })
	return media
}

// statusURL は投稿のページ。利用者名が無くても開ける形にする（いいねの書き出しに相手の名前が無いため）。
func statusURL(id string) string { return "https://x.com/i/web/status/" + id }

// fullTextOf は投稿の本文を作る。長文の投稿は全文に差し替え、短縮 URL は元の URL に戻す。
func fullTextOf(text string, created time.Time, base, extended entities, notes []noteTweetRecord) string {
	text = html.UnescapeString(text)
	if note, ok := matchNote(text, created, notes); ok {
		text = html.UnescapeString(note.NoteTweet.Core.Text)
		for _, u := range note.NoteTweet.Core.URLs {
			text = replaceURL(text, u.ShortURL, u.ExpandedURL)
		}
	}
	for _, u := range base.URLs {
		text = replaceURL(text, u.URL, u.ExpandedURL)
	}
	// 写真・動画そのものを指す短縮 URL は取り除く（写真は本文の下に出す）
	for _, m := range append(slices.Clone(base.Media), extended.Media...) {
		if m.URL != "" {
			text = strings.ReplaceAll(text, m.URL, "")
		}
	}
	return strings.TrimSpace(text)
}

func replaceURL(text, short, expanded string) string {
	if short == "" || expanded == "" {
		return text
	}
	return strings.ReplaceAll(text, short, expanded)
}

// noteMatchSeconds は長文の全文と投稿を同じものとみなす、時刻の差の上限。
const noteMatchSeconds = 5

// matchNote は途中で切れた投稿に対応する長文を探す。ID が書き出されないので、
// 時刻がほぼ同じで、切れるまでの文が全文の先頭と同じものを選ぶ。
func matchNote(text string, created time.Time, notes []noteTweetRecord) (noteTweetRecord, bool) {
	head := text
	if index := strings.LastIndex(head, "https://t.co/"); index > 0 {
		head = head[:index]
	}
	head = compact(strings.TrimRight(strings.TrimSpace(head), "…"))
	if head == "" {
		return noteTweetRecord{}, false
	}
	for _, note := range notes {
		at, ok := parseTime(note.NoteTweet.CreatedAt)
		if !ok || at.Sub(created).Abs() > noteMatchSeconds*time.Second {
			continue
		}
		if strings.HasPrefix(compact(html.UnescapeString(note.NoteTweet.Core.Text)), head) {
			return note, true
		}
	}
	return noteTweetRecord{}, false
}

// compact は空白を取り除く（改行の扱いの違いで一致しなくなるのを避ける）。
func compact(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, text)
}

// maxTitleRunes は一覧に出す見出しの長さ。
const maxTitleRunes = 60

// firstLine は最初の行を limit 文字までに切る。
func firstLine(text string, limit int) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	line = strings.TrimSpace(line)
	if runes := []rune(line); len(runes) > limit {
		return string(runes[:limit]) + "…"
	}
	return line
}

// parseTime は書き出しにある2通りの時刻を読む。どちらもゾーン付きなので time.Local には左右されない。
func parseTime(value string) (time.Time, bool) {
	for _, layout := range []string{time.RFC3339, time.RubyDate} {
		if t, err := time.Parse(layout, value); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

const (
	// twitterEpochMillis は ID に入っている時刻の起点（2010-11-04 の UNIX ミリ秒。X の仕様の定数）。
	twitterEpochMillis = 1288834974657
	// firstTimedTweetID は時刻が入った最初の ID（X の仕様の定数）。これより小さい ID は連番で、日時が分からない。
	firstTimedTweetID = 29700859247
)

// tweetTime は投稿の ID から投稿の日時を取り出す。
func tweetTime(id string) (time.Time, bool) {
	number, err := strconv.ParseInt(id, 10, 64)
	if err != nil || number < firstTimedTweetID {
		return time.Time{}, false
	}
	return time.UnixMilli(number>>22 + twitterEpochMillis), true
}

func readError(lang string, entry sdk.SourceEntry, err error) error {
	return fmt.Errorf("%s: %w", tr(lang, "ERROR_READ_ENTRY", "path", entry.Path), err)
}

// openValue は data/*.js の "=" より後ろを読む位置まで進める。
func openValue(entry sdk.SourceEntry) (io.ReadCloser, *bufio.Reader, error) {
	body, err := entry.Open()
	if err != nil {
		return nil, nil, err
	}
	reader := bufio.NewReaderSize(body, 64*1024)
	if bom, err := reader.Peek(3); err == nil && string(bom) == "\ufeff" {
		_, _ = reader.Discard(3)
	}
	// 変数名は短い。"=" が見つからない大きなファイルを最後まで読まないよう、先頭だけを見る
	head, _ := reader.Peek(256)
	index := strings.IndexByte(string(head), '=')
	name := strings.TrimSpace(string(head[:max(index, 0)]))
	if index < 0 || (!strings.HasPrefix(name, "window.YTD.") && name != "window.__THAR_CONFIG") {
		_ = body.Close()
		return nil, nil, errNotTwitter
	}
	_, _ = reader.Discard(index + 1)
	return body, reader, nil
}

func readObject(entry sdk.SourceEntry, value any) error {
	body, reader, err := openValue(entry)
	if err != nil {
		return err
	}
	defer func() { _ = body.Close() }()
	return json.NewDecoder(reader).Decode(value)
}

// readArray は配列を1要素ずつ読む（丸ごとメモリに載せない）。X の書き出しではないファイルは読み飛ばす。
func readArray[T any](lang string, entries []sdk.SourceEntry, each func(T)) error {
	for _, entry := range entries {
		err := func() error {
			body, reader, err := openValue(entry)
			if err != nil {
				return err
			}
			defer func() { _ = body.Close() }()
			decoder := json.NewDecoder(reader)
			if token, err := decoder.Token(); err != nil {
				return err
			} else if token != json.Delim('[') {
				return fmt.Errorf("array is expected")
			}
			for decoder.More() {
				var value T
				if err := decoder.Decode(&value); err != nil {
					return err
				}
				each(value)
			}
			_, err = decoder.Token()
			return err
		}()
		if err != nil && !errors.Is(err, errNotTwitter) {
			return readError(lang, entry, err)
		}
	}
	return nil
}
