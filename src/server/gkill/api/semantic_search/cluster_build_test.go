package semantic_search

import (
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// 言葉の表のベクトルを「話題」に見立てて、記録を合成する。本物のモデルの向きなので、名前の付き方まで確かめられる。
// モデルは動かさない。

type clusterFixture struct {
	t      *testing.T
	random *rand.Rand
	words  *clusterVocabulary
	images *clusterVocabulary
	store  map[space]*vectorStore
	// members は、分けるもの（userState.readClusterMembers の代わり）
	members map[space]map[textKey]clusterMember
	// imageVersion は画像のモデルの版。空なら画像のモデルが無い
	imageVersion string
	textVersion  string
	wordOf       map[textKey]string
	builds       int
}

func newClusterFixture(t *testing.T) *clusterFixture {
	t.Helper()
	f := &clusterFixture{
		t: t, random: rand.New(rand.NewPCG(1, 2)), store: map[space]*vectorStore{}, wordOf: map[textKey]string{},
		members: map[space]map[textKey]clusterMember{spaceText: {}, spaceImage: {}},
	}
	var err error
	if f.words, f.textVersion, err = readVocabulary(spaceText); err != nil {
		t.Fatal(err)
	}
	if f.images, f.imageVersion, err = readVocabulary(spaceImage); err != nil {
		t.Fatal(err)
	}
	for _, sp := range spaces {
		if f.store[sp], err = openVectorStore(filepath.Join(t.TempDir(), "testuser", string(sp)), "test"); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

// vectorNear は、言葉の向きの近くに散らばるベクトル。common はどのベクトルにも共通の成分の大きさ。
func (f *clusterFixture) vectorNear(words *clusterVocabulary, word string, common float32) []float32 {
	f.t.Helper()
	at, exist := words.numbers[word]
	if !exist {
		f.t.Fatalf("言葉の表に %q が無い", word)
	}
	vector := slices.Clone(words.vector(at))
	noise := make([]float32, len(vector))
	for d := range noise {
		noise[d] = float32(f.random.NormFloat64())
	}
	normalize(noise)
	for d := range vector {
		vector[d] += 0.35 * noise[d]
	}
	vector[0] += common
	normalize(vector)
	return vector
}

// add は、word の話題の記録を count 件足す。文には term を入れる。
func (f *clusterFixture) add(sp space, word string, term string, count int) []textKey {
	f.t.Helper()
	keys, vectors := []textKey{}, map[textKey][]float32{}
	for range count {
		text := fmt.Sprintf("%s の %s %d", word, term, len(f.wordOf))
		key := keyOfText(string(sp) + text)
		if sp == spaceText {
			vectors[key], f.members[sp][key] = f.vectorNear(f.words, word, 1.5), clusterMember{text: text, weight: 1}
		} else {
			vectors[key], f.members[sp][key] = f.vectorNear(f.images, word, 0.5), clusterMember{weight: 1}
		}
		f.wordOf[key] = word
		keys = append(keys, key)
	}
	// まとめて足すと並びが毎回変わり、分け方の境目が揺れる
	for _, key := range keys {
		if err := f.store[sp].add(map[textKey][]float32{key: vectors[key]}); err != nil {
			f.t.Fatal(err)
		}
	}
	return keys
}

func (f *clusterFixture) units(sp space) clusterUnits {
	units := clusterUnits{vectors: f.store[sp]}
	for i := range int32(f.store[sp].count()) {
		key := textKey(f.store[sp].record(i)[:recordScaleOffset])
		units.indexes, units.keys, units.weights = append(units.indexes, i), append(units.keys, key), append(units.weights, 1)
	}
	return units
}

// build は、BuildClusters と同じ順で作る。画像を文の概念へ入れるための向きは、中心に近い文の言葉から作る。
func (f *clusterFixture) build(previous *clusterSet) *clusterSet {
	f.t.Helper()
	f.builds++
	b := &clusterBuilder{previous: previous, members: f.members, texts: f.units(spaceText), images: f.units(spaceImage), now: time.Now(), generation: fmt.Sprint("g", f.builds), replaced: map[string][]int32{}}
	if err := b.buildTexts(f.t.Context(), f.textVersion); err != nil {
		f.t.Fatal(err)
	}
	if f.imageVersion != "" {
		dim := f.images.dim
		bridge := make([]float32, b.set.meta.TextLeafCount*dim)
		for leaf, keys := range f.nearestTexts(b.set) {
			for _, key := range keys {
				for d, v := range f.images.vector(f.images.numbers[f.wordOf[key]]) {
					bridge[leaf*dim+d] += v
				}
			}
			normalize(bridge[leaf*dim : (leaf+1)*dim])
		}
		if err := b.buildImages(f.t.Context(), f.imageVersion, bridge, "mark"); err != nil {
			f.t.Fatal(err)
		}
	}
	b.finish()
	b.set.path = filepath.Join(f.t.TempDir(), "testuser", clustersFileName)
	if err := b.set.write(); err != nil {
		f.t.Fatal(err)
	}
	read, err := readClusterSet(b.set.path)
	if err != nil {
		f.t.Fatalf("書いた分類を読めない: %v", err)
	}
	return read
}

func (f *clusterFixture) nearestTexts(set *clusterSet) [][]textKey {
	nearest := make([][]textKey, set.meta.TextLeafCount)
	for _, key := range set.bridgeTexts(f.members[spaceText]) {
		leaf := set.assigned[key].leaf
		nearest[leaf] = append(nearest[leaf], key)
	}
	return nearest
}

func everythingVisible(textKey) bool { return true }

// leafOf は、その話題の記録がいちばん多く入った個別の概念。
func (f *clusterFixture) leafOf(set *clusterSet, word string, sp space) int32 {
	f.t.Helper()
	counts := map[int32]int{}
	for key := range f.members[sp] {
		if f.wordOf[key] == word {
			counts[set.assigned[key].leaf]++
		}
	}
	best := noCluster
	for leaf, count := range counts {
		if leaf != noCluster && (best == noCluster || count > counts[best]) {
			best = leaf
		}
	}
	if best == noCluster {
		f.t.Fatalf("%s の概念が無い", word)
	}
	return best
}

// themes は、近い話題の集まり。
var themes = [][]string{
	{"睡眠", "頭痛", "運動", "体重"}, {"ラーメン", "寿司", "カレー", "パン"}, {"プログラミング", "データベース", "サーバー", "バグの修正"},
	{"猫", "犬", "鳥", "魚"}, {"電車", "バス", "飛行機", "自転車"}, {"音楽", "映画", "読書", "ゲーム"},
}

func (f *clusterFixture) addThemes(count int) {
	for _, theme := range themes {
		for _, word := range theme {
			if _, exist := f.words.numbers[word]; exist {
				f.add(spaceText, word, "記録", count)
			}
		}
	}
}

// 近い話題が同じ広い概念に入り、名前が中身を表し、重ならない。
func TestClusterTreeNamesAndGroups(t *testing.T) {
	f := newClusterFixture(t)
	f.imageVersion = ""
	f.addThemes(30)
	set := f.build(nil)

	parentsOf := map[string]int32{}
	for _, theme := range themes {
		for _, word := range theme {
			if _, exist := f.words.numbers[word]; !exist {
				continue
			}
			leaf := f.leafOf(set, word, spaceText)
			parentsOf[word] = leaf
			if ancestors := set.ancestorsOf(leaf); len(ancestors) != 0 {
				parentsOf[word] = ancestors[0]
			}
		}
	}
	if parentsOf["ラーメン"] != parentsOf["寿司"] || parentsOf["ラーメン"] == parentsOf["電車"] {
		t.Errorf("広い概念のまとまり = %v", parentsOf)
	}
	for i := range set.meta.Nodes {
		node := int32(i)
		name := set.nameOf(node, everythingVisible)
		if name == "" {
			t.Errorf("名前が無い: %+v", set.meta.Nodes[i])
		}
		for _, other := range slices.Concat(set.siblingsOf(node), set.ancestorsOf(node)) {
			if other != node && set.nameOf(other, everythingVisible) == name {
				t.Errorf("親か兄弟と同じ名前: %s", name)
			}
		}
		// 隠した記録にしか無い語を、名前として見せない
		if hidden := set.nameOf(node, func(textKey) bool { return false }); hidden != "" {
			if _, isWord := f.words.numbers[hidden]; !isWord {
				t.Errorf("見えない記録の語が名前に出ている: %s", hidden)
			}
		}
	}
	same := 0
	for word := range parentsOf {
		if set.nameOf(f.leafOf(set, word, spaceText), everythingVisible) == word {
			same++
		}
	}
	if same*2 < len(parentsOf) {
		t.Errorf("話題そのものの言葉が名前になったのは %d / %d", same, len(parentsOf))
	}
}

// 記録が増えても ID と名前が変わらない。新しい話題には新しい ID が付き、消えた話題の ID は使い回さない。
func TestClusterIDsSurviveRebuild(t *testing.T) {
	f := newClusterFixture(t)
	f.imageVersion = ""
	f.addThemes(30)
	first := f.build(nil)
	sushi := f.leafOf(first, "寿司", spaceText)
	sushiID, sushiName := first.idOf(sushi), first.nameOf(sushi, everythingVisible)

	f.addThemes(10)
	f.add(spaceText, "地震", "記録", 40)
	second := f.build(first)
	if kept, exist := second.nodeOf(sushiID); !exist || kept != f.leafOf(second, "寿司", spaceText) || second.nameOf(kept, everythingVisible) != sushiName {
		t.Errorf("寿司の概念の ID が引き継がれていない")
	}
	keptCount := 0
	for id := range first.numbers {
		if _, exist := second.numbers[id]; exist {
			keptCount++
		} else if _, isRecorded := second.meta.Replaced[id]; !isRecorded {
			t.Errorf("無くなった概念の行き先が残っていない: %s", id)
		}
	}
	if keptCount*10 < len(first.numbers)*7 {
		t.Errorf("引き継いだ ID = %d / %d", keptCount, len(first.numbers))
	}
	quake := second.idOf(f.leafOf(second, "地震", spaceText))
	if _, exist := first.numbers[quake]; exist {
		t.Error("新しい話題に、前の概念の ID が付いている")
	}

	// 寿司の記録が全部消えて、別の話題が増える
	for key := range f.members[spaceText] {
		if f.wordOf[key] == "寿司" {
			delete(f.members[spaceText], key)
		}
	}
	f.store[spaceText].records = slices.Collect(func(yield func(byte) bool) {
		for i := range int32(f.store[spaceText].count()) {
			record := f.store[spaceText].record(i)
			if f.wordOf[textKey(record[:recordScaleOffset])] == "寿司" {
				continue
			}
			for _, b := range record {
				if !yield(b) {
					return
				}
			}
		}
	})
	third := f.build(second)
	if _, exist := third.numbers[sushiID]; exist {
		t.Error("無くなった話題の ID が、別の概念に付いている")
	}
	if into, isRecorded := third.meta.Replaced[sushiID]; !isRecorded || len(into) != 0 {
		t.Errorf("無くなった話題の行き先 = %v", into)
	}
}

// 画像は、合う文の概念へ入る。合うものの無い画像は、画像だけの概念になって名前が付く。ID は作り直しても変わらない。
func TestClusterTreeHoldsImages(t *testing.T) {
	f := newClusterFixture(t)
	f.addThemes(30)
	cats := f.add(spaceImage, "猫", "", 20)
	ramen := f.add(spaceImage, "ラーメン", "", 20)
	flowers := f.add(spaceImage, "花", "", 20)
	set := f.build(nil)

	shareIn := func(keys []textKey, leaf int32) float64 {
		count := 0
		for _, key := range keys {
			set.assigned[key].each(func(of int32, _ float32) {
				if of == leaf {
					count++
				}
			})
		}
		return float64(count) / float64(len(keys))
	}
	for word, keys := range map[string][]textKey{"猫": cats, "ラーメン": ramen} {
		if share := shareIn(keys, f.leafOf(set, word, spaceText)); share < 0.8 {
			t.Errorf("%s の画像のうち、文の概念に入ったのは %.2f", word, share)
		}
	}
	flower := f.leafOf(set, "花", spaceImage)
	if share := shareIn(flowers, flower); !set.meta.Nodes[flower].IsImage || share < 0.8 {
		t.Errorf("花の画像の概念 = %+v %.2f", set.meta.Nodes[flower], share)
	}
	if name := set.nameOf(flower, everythingVisible); name == "" {
		t.Error("画像だけの概念に名前が無い")
	}

	f.add(spaceImage, "花", "", 5)
	again := f.build(set)
	if again.idOf(f.leafOf(again, "花", spaceImage)) != set.idOf(flower) {
		t.Error("画像だけの概念の ID が変わった")
	}
}

// 文が1つも無くても、画像だけで木ができる。
func TestClusterTreeWithoutTexts(t *testing.T) {
	f := newClusterFixture(t)
	for _, word := range []string{"猫", "ラーメン", "花"} {
		f.add(spaceImage, word, "", 15)
	}
	set := f.build(nil)
	if len(set.roots) < 3 || set.leafOf(f, "猫") == set.leafOf(f, "花") {
		t.Errorf("画像だけの木 = %+v", set.meta.Nodes)
	}
}

func (s *clusterSet) leafOf(f *clusterFixture, word string) int32 {
	return f.leafOf(s, word, spaceImage)
}

// 2つの話題のどちらにも同じくらい近い記録は、両方に入る。
func TestClusterSecondMembership(t *testing.T) {
	set := &clusterSet{meta: clusterMeta{MinSimilarity: 0.1, TextLeafCount: 3}}
	for name, tt := range map[string]struct {
		similarities []float32
		leaf, second int32
	}{
		"両方に近い":      {[]float32{0.5, 0.48, 0.1}, 0, 1},
		"1つだけに近い":    {[]float32{0.5, 0.3, 0.1}, 0, noCluster},
		"どれからも遠い":    {[]float32{0.05, 0.04, 0.01}, noCluster, noCluster},
		"2番目は境目より遠い": {[]float32{0.11, 0.09, 0}, 0, noCluster},
	} {
		if a := set.choose(spaceText, tt.similarities); a.leaf != tt.leaf || a.second != tt.second {
			t.Errorf("%s = %+v", name, a)
		}
	}
}

// 記録がほとんど同じなら、広い概念の分け方・ID・名前も変わらない。
func TestClusterGroupsSurviveRebuild(t *testing.T) {
	f := newClusterFixture(t)
	f.imageVersion = ""
	f.addThemes(30)
	first := f.build(nil)
	f.addThemes(2)
	second := f.build(first)
	if len(first.meta.Nodes) == first.meta.TextLeafCount {
		t.Fatal("広い概念が無い")
	}
	lost := 0
	for i, node := range first.meta.Nodes {
		now, exist := second.nodeOf(node.ID)
		if !exist {
			lost++
			if i >= first.meta.TextLeafCount {
				t.Errorf("広い概念 %s が無くなった", first.nameOf(int32(i), everythingVisible))
			}
			continue
		}
		if i < first.meta.TextLeafCount && second.meta.Nodes[now].Size < 0.6*node.Size {
			continue // 記録が増えて2つに分かれた。ID は片方が引き継ぎ、名前はその中身のものになる
		}
		parentID := func(set *clusterSet, node int32) string {
			if parent := set.meta.Nodes[node].Parent; parent != noParent {
				return set.idOf(parent)
			}
			return ""
		}
		if parentID(first, int32(i)) != parentID(second, now) || first.nameOf(int32(i), everythingVisible) != second.nameOf(now, everythingVisible) {
			t.Errorf("%s の場所か名前が変わった: %s", first.nameOf(int32(i), everythingVisible), second.nameOf(now, everythingVisible))
		}
	}
	// 個別の概念は、境目の記録しだいで1つ2つは入れ替わる
	if lost*10 > first.meta.TextLeafCount {
		t.Errorf("無くなった概念 = %d / %d", lost, first.meta.TextLeafCount)
	}
}

// 近い概念とみなすのは、いちばん近い概念との差が小さいものだけ。文の概念と画像だけの概念は比べない。
func TestEachClose(t *testing.T) {
	// 概念 0〜3 の向きと、文 (0.8, 0.7, 0.4, 0) との近さ: 約 0.70・0.62・0.35・0。4 は画像だけの概念
	const dim = 4
	key, image := keyOfText("文"), keyOfText("画像")
	storeOf := func(key textKey, vector ...float32) *vectorStore {
		store := &vectorStore{dim: dim, index: map[textKey]int32{key: 0}}
		normalize(vector)
		record, err := store.encodeRecord(key, vector)
		if err != nil {
			t.Fatal(err)
		}
		store.records = record
		return store
	}
	centers := []float32{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}
	set := &clusterSet{
		meta:   clusterMeta{Dim: dim, ImageDim: dim, TextLeafCount: 4, TextNodeCount: 4, ImageLeafCount: 1, MinSimilarity: 0.3, ImageMinSimilarity: 0.3},
		mean:   make([]float32, dim),
		leaves: centers, imageMean: make([]float32, dim), imageLeaves: append(slices.Clone(centers), 1, 0, 0, 0),
		assignedFrom: map[space]assignedVectors{
			spaceText:  {vectors: storeOf(key, 0.8, 0.7, 0.4, 0)},
			spaceImage: {vectors: storeOf(image, 0.8, 0.7, 0.4, 0)},
		},
	}
	closeTo := func(key textKey, a assignment) []int32 {
		found := []int32{}
		set.eachClose(key, a, []int32{noCluster, 0, 1, 2, 3, 4}, func(leaf int32, _ float32) { found = append(found, leaf) })
		return found
	}
	of := set.choose(spaceText, []float32{0.704, 0.616, 0.352, 0})
	if got := closeTo(key, of); !slices.Equal(got, []int32{0, 1}) {
		t.Errorf("文に近い概念 = %v", got)
	}
	inText := assignment{leaf: 0, second: noCluster, distance: 1 - 0.704, isImage: true}
	if got := closeTo(image, inText); !slices.Equal(got, []int32{0, 1}) {
		t.Errorf("文の概念に入った画像に近い概念 = %v", got)
	}
	alone := assignment{leaf: 4, second: noCluster, distance: 1 - 0.704, isImage: true}
	if got := closeTo(image, alone); !slices.Equal(got, []int32{4}) {
		t.Errorf("画像だけの概念に入った画像に近い概念 = %v", got)
	}
	if got := closeTo(key, assignment{leaf: noCluster, second: noCluster, distance: 1}); len(got) != 0 {
		t.Errorf("未分類の文に近い概念 = %v", got)
	}
}

// 引き継ぐときも、中身が1つだけの入れ物は残さず、新しい概念は近いまとまりへ入れる。
func TestKeptGroups(t *testing.T) {
	// 前: 0,1,2 は広い概念 5 の中（0,1 は中の概念 6）。3,4 は広い概念 7
	previous := &clusterSet{meta: clusterMeta{TextLeafCount: 5, Nodes: []clusterNode{
		{Parent: 6}, {Parent: 6}, {Parent: 5}, {Parent: 7}, {Parent: 7}, {Parent: noParent}, {Parent: 5}, {Parent: noParent},
	}}}
	previous.index()
	centers := []float32{1, 0, 0 /* 前の 0 */, 1, 0, 0 /* 前の 2 */, 0, 1, 0 /* 前の 3 */, 0, 1, 0 /* 前の 4 */, 0.9, 0.1, 0 /* 新しい */, 0, 0, 1 /* 新しく、どれからも遠い */}
	got := keptGroups(previous, []int32{0, 2, 3, 4, noCluster, noCluster}, centers, []float32{1, 1, 1, 1, 1, 1}, 3, 0.3)
	// 中の概念 6 は、中身が1つになったので外れる
	if want := []int32{6, 6, 7, 7, 6, noParent, noParent, noParent}; !slices.Equal(got, want) {
		t.Errorf("親 = %v, want %v", got, want)
	}
	// 前の 4 が無くなると、7 の中身も1つになって外れる
	got = keptGroups(previous, []int32{0, 1, 2, 3}, centers[:12], []float32{1, 1, 1, 1}, 3, 0.3)
	if want := []int32{5, 5, 4, noParent, noParent, 4}; !slices.Equal(got, want) {
		t.Errorf("親 = %v, want %v", got, want)
	}
}

// 広い概念は必ず入れ子になり、中身が1つだけの入れ物は作らない。
func TestGroupClusters(t *testing.T) {
	random := rand.New(rand.NewPCG(7, 8))
	for _, count := range []int{0, 1, 7, 8, 39, 40, 168, 256} {
		centers, weights := []float32{}, []float32{}
		for i := range count {
			centers, weights = append(centers, topicVector(random, i%12)...), append(weights, float32(1+random.IntN(50)))
		}
		parents := groupClusters(centers, weights, testClusterDim, nil)
		children := map[int32]int{}
		roots := 0
		for i, parent := range parents {
			if parent == noParent {
				roots++
				continue
			}
			children[parent]++
			if int(parent) < count || int(parent) >= len(parents) || int(parent) == i {
				t.Fatalf("%d 個: 親の番号がおかしい: %d → %d", count, i, parent)
			}
		}
		for i := count; i < len(parents); i++ {
			if children[int32(i)] < 2 {
				t.Errorf("%d 個: 中身が %d 個の入れ物がある", count, children[int32(i)])
			}
		}
		if count >= minLeavesToGroup && (roots == count || roots > maxTopGroups) {
			t.Errorf("%d 個: いちばん上が %d 個", count, roots)
		}
	}
}

// 上の概念は、中身の近さだけでなく、名前にも合うように分ける。近さだけでは決められない概念は、名前の合うほうへ入る。
func TestRefineTopGroupsFollowsNames(t *testing.T) {
	words := &clusterVocabulary{words: []vocabularyWord{{wordWide, "食事"}, {wordWide, "仕事"}}, dim: 4, vectors: []float32{1, 0, 0, 0, 0, 1, 0, 0}}
	// 4 は、中身ではわずかに「仕事」のまとまりに近い（4つ目の値）が、言葉では「食事」に合う（1つ目の値）
	centers := []float32{
		0.9, 0, 0.43, 0,
		0.9, 0, 0.43, 0,
		0, 0.9, 0, 0.43,
		0, 0.9, 0, 0.43,
		0.36, 0, 0, 0.93,
	}
	weights := []float32{1, 1, 1, 1, 1}
	groups := [][]int32{{0, 1}, {2, 3, 4}}
	if got := refineTopGroups(groups, centers, weights, 4, nil, nil); !slices.Equal(got[1], []int32{2, 3, 4}) {
		t.Errorf("言葉の表が無いときに入れ直した: %v", got)
	}
	got := refineTopGroups(groups, centers, weights, 4, words.wordScores(centers), words)
	if !slices.Equal(got[0], []int32{0, 1, 4}) || !slices.Equal(got[1], []int32{2, 3}) {
		t.Errorf("名前の合うほうへ入っていない: %v", got)
	}
}

// 上の概念の名前は、いちばん大きい中身だけでなく、ほかの中身にも合う言葉にする。
func TestCoveringScoresPrefersWordForAllMembers(t *testing.T) {
	// 言葉0 は大きい概念にだけよく合い、言葉1 は全部にほどほどに合う
	scores := coveringScores([]int32{0, 1, 2}, []float32{0.9, 0.5, 0, 0.5, 0, 0.5}, leafHeaviness([]float32{100, 1, 1}), 2)
	if scores[0] >= scores[1] {
		t.Errorf("大きい中身だけに合う言葉を選ぶ: %v", scores)
	}
}

// まとめ方の世代が同じなら前のまとまりを引き継ぎ、変わっていたら、はじめからまとめ直す。
func TestGroupsAreRebuiltWhenGroupingVersionChanges(t *testing.T) {
	f := newClusterFixture(t)
	f.imageVersion = ""
	f.addThemes(30)
	first := f.build(nil)
	// 全部を1つの広い概念に入れた、良くないまとまりを前の分類にする
	top := int32(first.meta.TextLeafCount)
	first.meta.Nodes, first.meta.TextNodeCount = first.meta.Nodes[:top+1], int(top)+1
	for i := range first.meta.Nodes {
		first.meta.Nodes[i].Parent = top
	}
	first.meta.Nodes[top].Parent = noParent
	first.index()
	if same := f.build(first); len(same.roots) > 2 { // 新しくできた遠い概念は、単独で置かれることがある
		t.Errorf("同じ世代なのに、まとめ直した: いちばん上が %d 個", len(same.roots))
	}
	first.meta.GroupingVersion = groupingVersion - 1
	if changed := f.build(first); len(changed.roots) < 3 {
		t.Errorf("古い世代のまとまりを引き継いだ: いちばん上が %d 個", len(changed.roots))
	}
}

// 中の階層は、上の概念より具体的な名前を付けられるときだけ作る。
func TestIsMoreSpecific(t *testing.T) {
	words := &clusterVocabulary{words: []vocabularyWord{{wordWide, "食事"}, {wordMiddle, "麺類"}, {wordMiddle, "野球"}}}
	scores := []float32{
		0.4, 0.8, 0,
		0.4, 0.7, 0,
		0.9, 0.1, 0.2,
		0.8, 0.2, 0.1,
	}
	heaviness := []float32{1, 1, 1, 1}
	if !isMoreSpecific([]int32{0, 1}, 0, scores, heaviness, words) {
		t.Error("「麺類」のほうが合うのに、中の階層を作らない")
	}
	if isMoreSpecific([]int32{2, 3}, 0, scores, heaviness, words) {
		t.Error("「食事」より合う言葉が無いのに、中の階層を作る")
	}
}

// 仲間がほかのまとまりへ移ったら、最後の1つも取り残さずに移す。
func TestRefineTopGroupsLeavesNoOneBehind(t *testing.T) {
	// 0〜3 は1つ目の向き、4,5 は2つ目の向き。残りは、1つずつ違うばらつき
	const dim = 8
	centers := make([]float32, 6*dim)
	for i := range 6 {
		center := centers[i*dim : (i+1)*dim]
		center[i/4], center[2+i] = 1, 0.5
		normalize(center)
	}
	got := refineTopGroups([][]int32{{0, 1, 2}, {3}, {4, 5}}, centers, []float32{1, 1, 1, 1, 1, 1}, dim, nil, nil)
	if len(got) != 2 || !slices.Equal(got[0], []int32{0, 1, 2, 3}) || !slices.Equal(got[1], []int32{4, 5}) {
		t.Errorf("まとまり = %v", got)
	}
}
