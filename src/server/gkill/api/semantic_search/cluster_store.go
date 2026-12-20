package semantic_search

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/semantic"
)

// space はベクトルの空間。違うモデルのベクトルどうしは、長さが同じでも比べられない。
type space string

const (
	// spaceText は文（記録の文・ファイルの中の文）
	spaceText space = "t"
	// spaceImage は画像
	spaceImage space = "i"
)

var spaces = []space{spaceText, spaceImage}

// clusterNode は概念の木の1つ。番号（clusterMeta.Nodes の添字）は作り直すと変わる。外に見せるのは ID。
type clusterNode struct {
	// ID は作り直しても変わらない。中身が大きく変わった概念には引き継がない（inheritIDs）
	ID     string `json:"id"`
	Parent int32  `json:"parent"`
	// Word は言葉の表から選んだ名前。NameTerm があれば、特徴語のその語を名前にする
	Word     string        `json:"word,omitempty"`
	NameTerm string        `json:"name_term,omitempty"`
	Terms    []clusterTerm `json:"terms,omitempty"`
	// Size は作ったときの大きさ。並び順を、検索条件によらず同じにするために使う
	Size float32 `json:"size"`
	// IsImage は、どの文の概念にも合わなかった画像の概念か
	IsImage bool `json:"is_image,omitempty"`
}

// distanceScale は、画像の遠さを、文の遠さの目盛りに合わせるための式（offset + factor × 遠さ）。
// 違うモデルの近さは、そのままでは比べられない。
type distanceScale struct {
	Offset float32 `json:"offset"`
	Factor float32 `json:"factor"`
}

func (s distanceScale) apply(distance float32) float32 {
	if s.Factor == 0 {
		return distance
	}
	return max(0, s.Offset+s.Factor*distance)
}

type clusterMeta struct {
	ModelVersion string `json:"model_version"`
	// ImageModelVersion は、画像の所属を決めたモデル。画像を見ていなければ空
	ImageModelVersion string    `json:"image_model_version"`
	Generation        string    `json:"generation"`
	BuiltAt           time.Time `json:"built_at"`
	// VectorCount と ImageVectorCount は、作ったときに使った数
	VectorCount      int `json:"vector_count"`
	ImageVectorCount int `json:"image_vector_count"`
	Dim              int `json:"dim"`
	ImageDim         int `json:"image_dim"`
	// Nodes は、文の個別の概念（TextLeafCount 個）→ 文の広い概念（TextNodeCount まで）→ 画像だけの個別の概念（ImageLeafCount 個）→ その広い概念 の順
	Nodes          []clusterNode `json:"nodes"`
	TextLeafCount  int           `json:"text_leaf_count"`
	TextNodeCount  int           `json:"text_node_count"`
	ImageLeafCount int           `json:"image_leaf_count"`
	// GroupingVersion は、広い概念へのまとめ方の世代（groupingVersion）
	GroupingVersion int `json:"grouping_version"`
	// MovedLeafCount は、広い概念をはじめからまとめ直した後に、できたり無くなったりした個別の概念の数
	MovedLeafCount int `json:"moved_leaf_count"`
	// MinSimilarity と ImageMinSimilarity より中心に近くないものは未分類
	MinSimilarity      float32 `json:"min_similarity"`
	ImageMinSimilarity float32 `json:"image_min_similarity"`
	// BridgeScale は文の概念へ入れた画像の、ImageScale は画像だけの概念の、遠さの目盛り
	BridgeScale distanceScale `json:"bridge_scale"`
	ImageScale  distanceScale `json:"image_scale"`
	// BridgeMark は、画像を文の概念へ入れるのに使った文の見分け。増えたら、画像の所属を決め直す
	BridgeMark string `json:"bridge_mark"`
	// Replaced は、無くなった概念の ID → 中身の多くが移った先の ID（散らばって無くなったなら空）
	Replaced map[string][]string `json:"replaced"`
}

// clusterSet は概念の分類。中心は作り直すまで動かさず、後から足されたベクトルは同じ中心へ割り当てる。
type clusterSet struct {
	path string
	meta clusterMeta
	// mean と leaves は文の平均と、文の個別の概念の中心
	mean, leaves []float32
	// imageMean は画像の平均。imageLeaves は画像のモデルでの中心で、文の個別の概念（比べる文が無ければ全部 0）→ 画像だけの個別の概念 の順
	imageMean, imageLeaves []float32
	// assigned は文・画像の見分け → 所属
	assigned map[textKey]assignment
	// assignedFrom は、割り当て終えたベクトルの入れ物と件数（同じなら、足りないものを探さなくてよい）
	assignedFrom map[space]assignedVectors
	customNames  map[string]customName
	end          int64

	// 下は meta から作る
	numbers  map[string]int32
	children [][]int32
	roots    []int32
}

type assignedVectors struct {
	vectors *vectorStore
	count   int
}

type assignment struct {
	// leaf はいちばん近い個別の概念の番号（clusterMeta.Nodes の添字）。noCluster なら未分類
	leaf int32
	// second は、同じくらい近いもう1つの概念。無ければ noCluster
	second int32
	// distance と secondDistance は中心からの遠さ（1 - 近さ。画像は文の目盛りに合わせてある）
	distance, secondDistance float32
	// isAdded は、分類を作った後に足されたものか
	isAdded bool
	// isImage は画像か
	isImage bool
}

// each は、属する概念を順に渡す（未分類なら noCluster を1回）。
func (a assignment) each(do func(leaf int32, distance float32)) {
	do(a.leaf, a.distance)
	if a.second != noCluster {
		do(a.second, a.secondDistance)
	}
}

// 分類のファイルの形（リトルエンディアン）:
//
//	目印8 | 見出しの長さ uint32 | CRC32 | 見出し（長さ uint32・JSON・平均・中心の float32）
//	所属（固定長の繰り返し）: 見分け16 | 番号 uint16 | もう1つの番号 uint16 | flagAdded などの組み合わせ uint32 | 遠さ float32×2 | CRC32
const (
	clustersFileName      = "clusters.bin"
	clustersMagic         = "GKSCLU02"
	assignmentRecordBytes = len(textKey{}) + 20
	noClusterRecord       = math.MaxUint16
	flagAdded             = 1
	flagImage             = 2
	// UnassignedClusterID は、どの概念からも遠い記録のまとまりの ID
	UnassignedClusterID = find.UnassignedSemanticClusterID
)

// ErrInvalidClusterID は、概念の ID の形をしていないことを表す。
var ErrInvalidClusterID = errors.New("invalid semantic cluster id")

func checkClusterID(id string) error {
	if find.IsSemanticClusterID(id) {
		return nil
	}
	return fmt.Errorf("%w: %q", ErrInvalidClusterID, id)
}

// newClusterID は、generation で新しく作った number 番の概念の ID。
func newClusterID(generation string, number int) string {
	key := keyOfText(fmt.Sprintf("%s/%d", generation, number))
	return "c" + hex.EncodeToString(key[:6])
}

// index は meta から、木をたどるための対応を作る。
func (s *clusterSet) index() {
	s.numbers, s.children, s.roots = make(map[string]int32, len(s.meta.Nodes)), make([][]int32, len(s.meta.Nodes)), nil
	for i := range s.meta.Nodes {
		node := &s.meta.Nodes[i]
		s.numbers[node.ID] = int32(i)
		if node.Parent == noParent {
			s.roots = append(s.roots, int32(i))
		} else {
			s.children[node.Parent] = append(s.children[node.Parent], int32(i))
		}
	}
}

func (s *clusterSet) idOf(node int32) string {
	if node == noCluster {
		return UnassignedClusterID
	}
	return s.meta.Nodes[node].ID
}

// ancestorsOf は、いちばん上の概念から親までの番号。
func (s *clusterSet) ancestorsOf(node int32) []int32 {
	ancestors := []int32{}
	for parent := s.meta.Nodes[node].Parent; parent != noParent; parent = s.meta.Nodes[parent].Parent {
		ancestors = append(ancestors, parent)
	}
	slices.Reverse(ancestors)
	return ancestors
}

func (s *clusterSet) siblingsOf(node int32) []int32 {
	if parent := s.meta.Nodes[node].Parent; parent != noParent {
		return s.children[parent]
	}
	return s.roots
}

// leavesOf は、その概念の中の個別の概念の番号（自分が個別の概念なら自分だけ、未分類なら noCluster だけ）。
func (s *clusterSet) leavesOf(node int32) []int32 {
	if node == noCluster || len(s.children[node]) == 0 {
		return []int32{node}
	}
	leaves := []int32{}
	for _, child := range s.children[node] {
		leaves = append(leaves, s.leavesOf(child)...)
	}
	return leaves
}

// nodeOf は ID の指す概念の番号。今の分類に無ければ false。
func (s *clusterSet) nodeOf(id string) (int32, bool) {
	if id == UnassignedClusterID {
		return noCluster, true
	}
	node, exist := s.numbers[id]
	return node, exist
}

// imageLeafNode は imageLeaves の並びの番号 → 概念の番号。
func (s *clusterSet) imageLeafNode(i int) int32 {
	if i < s.meta.TextLeafCount {
		return int32(i)
	}
	return int32(s.meta.TextNodeCount + i - s.meta.TextLeafCount)
}

// centerOfLeaves は、その概念の中の中心を、大きさの平方根で重みを付けてまとめた向き。中心が1つも無ければ nil。
func (s *clusterSet) centerOfLeaves(node int32, dim int, centerOf func(leaf int32) []float32) []float32 {
	if node == noCluster || dim == 0 {
		return nil
	}
	sum, hasCenter := make([]float32, dim), false
	for _, leaf := range s.leavesOf(node) {
		weight := float32(math.Sqrt(float64(max(1e-6, s.meta.Nodes[leaf].Size))))
		for d, v := range centerOf(leaf) {
			sum[d] += weight * v
			hasCenter = hasCenter || v != 0
		}
	}
	if !hasCenter {
		return nil
	}
	normalize(sum)
	return sum
}

// textCenterOf は文のモデルでの向き。画像だけの概念なら nil。
func (s *clusterSet) textCenterOf(node int32) []float32 {
	return s.centerOfLeaves(node, s.meta.Dim, func(leaf int32) []float32 {
		if int(leaf) >= s.meta.TextLeafCount {
			return nil
		}
		return s.leaves[int(leaf)*s.meta.Dim : (int(leaf)+1)*s.meta.Dim]
	})
}

// imageCenterOf は画像のモデルでの向き。文の概念なら、代表の文を画像のモデルで計算したもの。無ければ nil。
func (s *clusterSet) imageCenterOf(node int32) []float32 {
	dim := s.meta.ImageDim
	return s.centerOfLeaves(node, dim, func(leaf int32) []float32 {
		i := int(leaf)
		if i >= s.meta.TextNodeCount {
			i += s.meta.TextLeafCount - s.meta.TextNodeCount
		}
		if len(s.imageLeaves) < (i+1)*dim {
			return nil
		}
		return s.imageLeaves[i*dim : (i+1)*dim]
	})
}

func floatBytes(values []float32) []byte {
	b := make([]byte, 0, 4*len(values))
	for _, v := range values {
		b = binary.LittleEndian.AppendUint32(b, math.Float32bits(v))
	}
	return b
}

func bytesToFloats(b []byte) []float32 {
	values := make([]float32, len(b)/4)
	for i := range values {
		values[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return values
}

func encodeAssignment(b []byte, key textKey, a assignment) []byte {
	from := len(b)
	number := func(leaf int32) uint16 {
		if leaf == noCluster {
			return noClusterRecord
		}
		return uint16(leaf)
	}
	b = append(b, key[:]...)
	b = binary.LittleEndian.AppendUint16(b, number(a.leaf))
	b = binary.LittleEndian.AppendUint16(b, number(a.second))
	flags := uint32(0)
	if a.isAdded {
		flags |= flagAdded
	}
	if a.isImage {
		flags |= flagImage
	}
	b = binary.LittleEndian.AppendUint32(b, flags)
	b = binary.LittleEndian.AppendUint32(b, math.Float32bits(a.distance))
	b = binary.LittleEndian.AppendUint32(b, math.Float32bits(a.secondDistance))
	return binary.LittleEndian.AppendUint32(b, crc32.ChecksumIEEE(b[from:]))
}

// decodeAssignment は encodeAssignment の逆。壊れているか、無い概念を指していれば false。
func decodeAssignment(record []byte, nodeCount int) (textKey, assignment, bool) {
	body := record[:assignmentRecordBytes-4]
	if crc32.ChecksumIEEE(body) != binary.LittleEndian.Uint32(record[assignmentRecordBytes-4:]) {
		return textKey{}, assignment{}, false
	}
	isKnown := true
	number := func(b []byte) int32 {
		n := binary.LittleEndian.Uint16(b)
		if n == noClusterRecord {
			return noCluster
		}
		isKnown = isKnown && int(n) < nodeCount
		return int32(n)
	}
	at := len(textKey{})
	flags := binary.LittleEndian.Uint32(body[at+4:])
	a := assignment{
		leaf: number(body[at:]), second: number(body[at+2:]), isAdded: flags&flagAdded != 0, isImage: flags&flagImage != 0,
		distance:       math.Float32frombits(binary.LittleEndian.Uint32(body[at+8:])),
		secondDistance: math.Float32frombits(binary.LittleEndian.Uint32(body[at+12:])),
	}
	return textKey(body[:at]), a, isKnown
}

func (s *clusterSet) write() error {
	meta, err := json.Marshal(s.meta)
	if err != nil {
		return fmt.Errorf("error at encode semantic clusters: %w", err)
	}
	head := binary.LittleEndian.AppendUint32(nil, uint32(len(meta)))
	head = append(head, meta...)
	for _, values := range [][]float32{s.mean, s.leaves, s.imageMean, s.imageLeaves} {
		head = append(head, floatBytes(values)...)
	}
	content := []byte(clustersMagic)
	content = binary.LittleEndian.AppendUint32(content, uint32(len(head)))
	content = binary.LittleEndian.AppendUint32(content, crc32.ChecksumIEEE(head))
	content = append(content, head...)
	for key, a := range s.assigned {
		content = encodeAssignment(content, key, a)
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return fmt.Errorf("error at create semantic cache dir: %w", err)
	}
	s.end = int64(len(content))
	return replaceFile(s.path, content)
}

var errBrokenClusters = errors.New("semantic cluster file is broken")

func readClusterSet(path string) (*clusterSet, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	const fixed = len(clustersMagic) + 8
	if len(content) < fixed+4 || string(content[:len(clustersMagic)]) != clustersMagic {
		return nil, errBrokenClusters
	}
	headBytes := int(binary.LittleEndian.Uint32(content[len(clustersMagic):]))
	if headBytes < 4 || headBytes > len(content)-fixed {
		return nil, errBrokenClusters
	}
	head := content[fixed : fixed+headBytes]
	if crc32.ChecksumIEEE(head) != binary.LittleEndian.Uint32(content[len(clustersMagic)+4:]) {
		return nil, errBrokenClusters
	}
	metaBytes := int(binary.LittleEndian.Uint32(head))
	if metaBytes > len(head)-4 {
		return nil, errBrokenClusters
	}
	set := &clusterSet{path: path, assigned: map[textKey]assignment{}, assignedFrom: map[space]assignedVectors{}}
	if err := json.Unmarshal(head[4:4+metaBytes], &set.meta); err != nil {
		return nil, errors.Join(errBrokenClusters, err)
	}
	floats := bytesToFloats(head[4+metaBytes:])
	if !set.meta.isValid() || len(floats) != set.meta.floatCount() {
		return nil, errBrokenClusters
	}
	take := func(count int) []float32 {
		taken := floats[:count:count]
		floats = floats[count:]
		return taken
	}
	set.mean, set.leaves = take(set.meta.Dim), take(set.meta.Dim*set.meta.TextLeafCount)
	set.imageMean, set.imageLeaves = take(set.meta.ImageDim), take(len(floats))
	set.index()
	at := fixed + headBytes
	for ; at+assignmentRecordBytes <= len(content); at += assignmentRecordBytes {
		key, a, isOK := decodeAssignment(content[at:at+assignmentRecordBytes], len(set.meta.Nodes))
		if !isOK {
			break // 書いている途中で止まった後ろは、次に割り当て直す
		}
		set.assigned[key] = a
	}
	set.end = int64(at)
	return set, nil
}

func (m *clusterMeta) floatCount() int {
	return m.Dim*(1+m.TextLeafCount) + m.ImageDim*(1+m.TextLeafCount+m.ImageLeafCount)
}

// isValid は、番号の範囲が正しいかを返す（壊れたファイルで、範囲の外を読まないため）。
func (m *clusterMeta) isValid() bool {
	if m.Dim < 0 || m.Dim > maxVectorDim || m.ImageDim < 0 || m.ImageDim > maxVectorDim || len(m.Nodes) >= noClusterRecord ||
		m.TextLeafCount < 0 || m.TextLeafCount > m.TextNodeCount || m.ImageLeafCount < 0 || m.TextNodeCount+m.ImageLeafCount > len(m.Nodes) {
		return false
	}
	for i := range m.Nodes {
		// 広い概念どうしの親は自分より前、個別の概念の親は後ろにある。たどると必ず終わること
		steps := 0
		for at := int32(i); at != noParent; at = m.Nodes[at].Parent {
			if at < 0 || int(at) >= len(m.Nodes) || steps > 3 {
				return false
			}
			steps++
		}
	}
	return true
}

// IsClusterAvailable は、その利用者の概念の分類が作ってあるか。画面を開くたびに聞かれるので、ファイルがあるかだけを見る
// （s.mu を待たない。中身が使えなければ、一覧の API が状態で答える）。
func IsClusterAvailable(userID string) bool {
	dir, err := CacheDir(userID)
	return err == nil && IsAvailable() && stampOf(filepath.Join(dir, clustersFileName)).size >= 0
}

// openClusters は概念の分類を開く。無い・壊れている・別のモデルのものなら nil。s.mu を持った状態で呼ぶ。
// キャッシュを消したときに気付けるよう、ファイルが変わっていないかは毎回見る。
func (s *userState) openClusters(ctx context.Context) (*clusterSet, error) {
	textVersion, isAvailable := ModelVersion()
	if !isAvailable {
		return nil, nil
	}
	path := filepath.Join(s.dir, clustersFileName)
	if stamp := stampOf(path); s.clusters == nil || s.clustersStamp != stamp {
		set, err := readClusterSet(path)
		if errors.Is(err, errBrokenClusters) || errors.Is(err, fs.ErrNotExist) {
			s.clusters = nil
			return nil, nil
		}
		if err != nil {
			return nil, fmt.Errorf("error at read semantic clusters: %w", err)
		}
		s.clusters, s.clustersStamp = set, stamp
	}
	set := s.clusters
	if set.meta.ModelVersion != textVersion {
		return nil, nil
	}
	var err error
	if set.customNames, err = s.readCustomNames(); err != nil {
		return nil, err
	}
	for _, sp := range spaces {
		version, isAvailable := modelVersionOf(sp)
		if !isAvailable || (sp == spaceImage && version != set.meta.ImageModelVersion) {
			continue
		}
		vectors, err := s.openVectors(sp, version)
		if err != nil {
			return nil, err
		}
		if err := set.assignMissing(ctx, sp, vectors); err != nil {
			return nil, err
		}
	}
	s.clustersStamp = stampOf(path)
	return set, nil
}

// assignMissing は、まだ所属の決まっていないベクトルを、いちばん近い概念へ割り当てる。
func (s *clusterSet) assignMissing(ctx context.Context, sp space, vectors *vectorStore) error {
	from := s.assignedFrom[sp]
	if from.vectors == vectors && from.count == vectors.count() {
		return nil
	}
	if dim := s.dimOf(sp); dim == 0 || dim != vectors.dim {
		return nil
	}
	missing := []int32{}
	for i := range int32(vectors.count()) {
		if _, exist := s.assigned[textKey(vectors.record(i)[:recordScaleOffset])]; !exist {
			missing = append(missing, i)
		}
	}
	if err := s.assign(ctx, sp, vectors, missing, true); err != nil {
		return err
	}
	if len(missing) != 0 {
		added := make([]byte, 0, len(missing)*assignmentRecordBytes)
		for _, i := range missing {
			key := textKey(vectors.record(i)[:recordScaleOffset])
			added = encodeAssignment(added, key, s.assigned[key])
		}
		if err := appendAt(s.path, s.end, added); err != nil {
			return err
		}
		s.end += int64(len(added))
	}
	s.assignedFrom[sp] = assignedVectors{vectors: vectors, count: vectors.count()}
	return nil
}

func (s *clusterSet) dimOf(sp space) int {
	if sp == spaceImage {
		return s.meta.ImageDim
	}
	return s.meta.Dim
}

const (
	// secondClusterMargin より差が小さければ、2番目に近い概念にも入れる。この差のあいだは、2番目も1番目と同じくらい当たっている
	secondClusterMargin = 0.05
	// closeClusterMargin は、いくつもの概念の全部に入る記録を探すときに「その概念にも近い」とみなす差。
	// 所属は近い1つか2つに絞ってあるので、所属だけで選ぶとほとんど残らない。これより差が大きいと、当たらないものが増える
	closeClusterMargin = 0.15
	// minBridgeSimilarity より近い画像だけを、文の概念へ入れる。届かない画像は、画像だけの概念へ回す
	minBridgeSimilarity = 0.25
)

func (s *clusterSet) assign(ctx context.Context, sp space, vectors *vectorStore, records []int32, isAdded bool) error {
	results := make([]assignment, len(records))
	dim, mean, centers := s.meta.Dim, s.mean, s.leaves
	if sp == spaceImage {
		dim, mean, centers = s.meta.ImageDim, s.imageMean, s.imageLeaves
	}
	if len(centers) == 0 {
		for i := range results {
			results[i] = assignment{leaf: noCluster, second: noCluster, distance: 1, isAdded: isAdded, isImage: sp == spaceImage}
		}
	} else if err := inParallel(ctx, len(records), 1024, func(from, to int) {
		batch := clusterInput{vectors: make([]float32, (to-from)*dim), dim: dim}
		vector := make([]float32, dim)
		for i := from; i < to; i++ {
			decodeRecord(vector, vectors.record(records[i]))
			centerVector(batch.vector(i-from), vector, mean)
		}
		similarities := similaritiesInBatch(batch, centers)
		k := len(centers) / dim
		for i := range to - from {
			a := s.choose(sp, similarities[i*k:(i+1)*k])
			a.isAdded, a.isImage = isAdded, sp == spaceImage
			results[from+i] = a
		}
	}); err != nil {
		return err
	}
	for n, i := range records {
		s.assigned[textKey(vectors.record(i)[:recordScaleOffset])] = results[n]
	}
	return nil
}

// eachClose は、所属 a の文（画像）から見て、いちばん近い概念と closeClusterMargin しか差の無い個別の概念を、leaves の中から順に渡す。
func (s *clusterSet) eachClose(key textKey, a assignment, leaves []int32, do func(leaf int32, distance float32)) {
	if a.leaf == noCluster {
		return
	}
	isImageLeaf := func(leaf int32) bool { return int(leaf) >= s.meta.TextNodeCount }
	sp, mean, centers, minimum, scale := spaceText, s.mean, s.leaves, s.meta.MinSimilarity, distanceScale{}
	if a.isImage {
		sp, mean, centers, minimum, scale = spaceImage, s.imageMean, s.imageLeaves, minBridgeSimilarity, s.meta.BridgeScale
		if isImageLeaf(a.leaf) {
			minimum, scale = s.meta.ImageMinSimilarity, s.meta.ImageScale
		}
	}
	vectors := s.assignedFrom[sp].vectors
	if vectors == nil {
		return
	}
	vector := vectors.vector(key)
	if vector == nil {
		return
	}
	centered := make([]float32, len(vector))
	centerVector(centered, vector, mean)
	for _, leaf := range leaves {
		// 文の概念と画像だけの概念では、近さの目盛りが違う
		if leaf == noCluster || isImageLeaf(leaf) != isImageLeaf(a.leaf) {
			continue
		}
		at := int(leaf)
		if isImageLeaf(leaf) {
			at += s.meta.TextLeafCount - s.meta.TextNodeCount
		}
		similarity := semantic.Dot(centered, centers[at*len(mean):(at+1)*len(mean)])
		if distance := scale.apply(1 - similarity); similarity >= minimum && distance-a.distance <= closeClusterMargin {
			do(leaf, distance)
		}
	}
}

// choose は、中心ごとの近さから所属を決める。
func (s *clusterSet) choose(sp space, similarities []float32) assignment {
	pick := func(from, to int, minimum float32, scale distanceScale, nodeOf func(int) int32) (assignment, bool) {
		best, second := -1, -1
		for i := from; i < to; i++ {
			switch {
			case best == -1 || similarities[i] > similarities[best]:
				best, second = i, best
			case second == -1 || similarities[i] > similarities[second]:
				second = i
			}
		}
		a := assignment{leaf: noCluster, second: noCluster, distance: 1}
		if best == -1 {
			return a, false
		}
		a.distance = scale.apply(1 - similarities[best])
		if similarities[best] < minimum {
			return a, false
		}
		a.leaf = nodeOf(best)
		if second != -1 && similarities[second] >= minimum && similarities[best]-similarities[second] < secondClusterMargin {
			a.second, a.secondDistance = nodeOf(second), scale.apply(1-similarities[second])
		}
		return a, true
	}
	if sp == spaceText {
		a, _ := pick(0, len(similarities), s.meta.MinSimilarity, distanceScale{}, func(i int) int32 { return int32(i) })
		return a
	}
	if a, isMember := pick(0, s.meta.TextLeafCount, minBridgeSimilarity, s.meta.BridgeScale, s.imageLeafNode); isMember {
		return a
	}
	a, _ := pick(s.meta.TextLeafCount, len(similarities), s.meta.ImageMinSimilarity, s.meta.ImageScale, s.imageLeafNode)
	return a
}
