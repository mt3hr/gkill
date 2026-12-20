package semantic_search

import (
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const testDim = 16

func testVector(seed uint64) []float32 {
	random := rand.New(rand.NewPCG(seed, 0))
	vector := make([]float32, testDim)
	squares := 0.0
	for i := range vector {
		vector[i] = float32(random.NormFloat64())
		squares += float64(vector[i]) * float64(vector[i])
	}
	for i := range vector {
		vector[i] /= float32(math.Sqrt(squares))
	}
	return vector
}

func openTestStore(t *testing.T, path string, version string) *vectorStore {
	t.Helper()
	store, err := openVectorStore(path, version)
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func addTestVectors(t *testing.T, store *vectorStore, from int, to int) {
	t.Helper()
	vectors := map[textKey][]float32{}
	for i := from; i < to; i++ {
		vectors[keyOfText(fmt.Sprint(i))] = testVector(uint64(i))
	}
	if err := store.add(vectors); err != nil {
		t.Fatal(err)
	}
}

// assertStore は、0 から count 件のベクトルが読めて、近さが元の値とほぼ同じことを見る。
func assertStore(t *testing.T, store *vectorStore, count int) {
	t.Helper()
	if len(store.index) != count {
		t.Errorf("件数 = %d, want %d", len(store.index), count)
	}
	query := testVector(1 << 32)
	for i := range count {
		want := float64(0)
		for j, v := range testVector(uint64(i)) {
			want += float64(v) * float64(query[j])
		}
		got, exist := store.similarity(query, keyOfText(fmt.Sprint(i)))
		if !exist || math.Abs(float64(got)-want) > 0.01 {
			t.Errorf("%d: 近さ = %v (%v), want %v", i, got, exist, want)
		}
	}
}

func TestVectorStoreAppendsAndReopens(t *testing.T) {
	path := filepath.Join(t.TempDir(), "testuser", vectorsFileNames[spaceText])
	store := openTestStore(t, path, "v1")
	addTestVectors(t, store, 0, 3)
	addTestVectors(t, store, 2, 7) // 2 は前と同じもの。飛ばす
	assertStore(t, store, 7)
	if store.isStale() {
		t.Error("自分で書いた後に「ほかで変わった」と見ている")
	}

	reopened := openTestStore(t, path, "v1")
	assertStore(t, reopened, 7)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := int64(reopened.headerBytes() + 7*reopened.recordBytes()); info.Size() != want {
		t.Errorf("ファイルの大きさ = %d, want %d", info.Size(), want)
	}

	// 別のバージョンのモデルのものは使わず、足したときに置き換わる
	other := openTestStore(t, path, "v2")
	assertStore(t, other, 0)
	addTestVectors(t, other, 0, 1)
	assertStore(t, openTestStore(t, path, "v2"), 1)
	assertStore(t, openTestStore(t, path, "v1"), 0)
	if !reopened.isStale() {
		t.Error("置き換わったことに気付いていない")
	}
}

// 書いている途中で電源が落ちると末尾が切れる。残った分を使い、次に足すときに続きから書く。
// snapshot は、ロックを放した後に読むためのもの。足している最中に読んでも止まらず、中身も変わらない
// （対応表を共有していたころは、Go がプログラムごと終了させていた）。
func TestVectorStoreSnapshotIsReadableWhileAdding(t *testing.T) {
	store := openTestStore(t, filepath.Join(t.TempDir(), "vectors.bin"), "v1")
	addTestVectors(t, store, 0, 100)
	snapshot := store.snapshot()
	done := make(chan struct{})
	go func() {
		defer close(done)
		for n := range 200 {
			for i := range 100 {
				if snapshot.vector(keyOfText(fmt.Sprint(i))) == nil {
					t.Errorf("%d 回目: %d 件目が読めない", n, i)
					return
				}
			}
		}
	}()
	for i := 100; i < 400; i++ {
		addTestVectors(t, store, i, i+1)
	}
	<-done
	if snapshot.count() != 100 || snapshot.has(keyOfText("100")) {
		t.Errorf("後から足したものが見えている（%d 件）", snapshot.count())
	}
}

func TestVectorStoreRecoversFromBrokenFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), vectorsFileNames[spaceText])
	store := openTestStore(t, path, "v1")
	addTestVectors(t, store, 0, 5)
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	fourth := store.headerBytes() + 4*store.recordBytes()
	// map の順に書かれるので、どの文が何番目かは毎回違う。件数で見る
	for name, broken := range map[string]struct {
		content []byte
		want    int
	}{
		"最後の記録が途中まで":  {content[:fourth+10], 4},
		"最後の記録の中身が違う": {append(append([]byte{}, content[:fourth+30]...), make([]byte, len(content)-fourth-30)...), 4},
		"先頭だけ":        {content[:10], 0},
		"空":           {nil, 0},
		"別のファイル":      {[]byte("this is not a vector file at all"), 0},
	} {
		if err := os.WriteFile(path, broken.content, 0o600); err != nil {
			t.Fatal(err)
		}
		recovered := openTestStore(t, path, "v1")
		if len(recovered.index) != broken.want {
			t.Errorf("%s: 件数 = %d, want %d", name, len(recovered.index), broken.want)
		}
		addTestVectors(t, recovered, 0, 8)
		assertStore(t, recovered, 8)
		assertStore(t, openTestStore(t, path, "v1"), 8)
	}
}

func TestVectorStoreSweepsOnlyLongUnused(t *testing.T) {
	path := filepath.Join(t.TempDir(), vectorsFileNames[spaceText])
	store := openTestStore(t, path, "v1")
	addTestVectors(t, store, 0, 4)
	used := func(indexes ...int) map[textKey]struct{} {
		keys := map[textKey]struct{}{}
		for _, i := range indexes {
			keys[keyOfText(fmt.Sprint(i))] = struct{}{}
		}
		return keys
	}
	now := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, step := range []struct {
		day         int
		used        map[textKey]struct{}
		wantRemoved int
		wantCount   int
	}{
		{day: 0, used: used(0, 1), wantCount: 4},                               // 2 と 3 が使われなくなった
		{day: 20, used: used(0, 1, 2), wantCount: 4},                           // 2 は戻ってきた
		{day: 29, used: used(0, 1), wantCount: 4},                              // 2 はここから数え直し
		{day: 30, used: used(0, 1), wantRemoved: 1, wantCount: 3},              // 3 だけ消える
		{day: 59, used: used(0, 1), wantRemoved: 1, wantCount: 2},              // 2 も消える
		{day: 100, used: used(0, 1), wantRemoved: 0, wantCount: 2},             // 使っているものは消えない
		{day: 101, used: map[textKey]struct{}{}, wantRemoved: 0, wantCount: 2}, // 何も見えない日が1日あっても消えない
		{day: 102, used: used(0, 1), wantRemoved: 0, wantCount: 2},             // 見えるようになれば元どおり
	} {
		removed, err := openTestStore(t, path, "v1").sweep(step.used, now.AddDate(0, 0, step.day))
		if err != nil {
			t.Fatal(err)
		}
		if got := openTestStore(t, path, "v1"); removed != step.wantRemoved || len(got.index) != step.wantCount {
			t.Errorf("%d 日目: 消した数 = %d 残り = %d, want %d / %d", step.day, removed, len(got.index), step.wantRemoved, step.wantCount)
		}
	}
	assertStore(t, openTestStore(t, path, "v1"), 2)
}
