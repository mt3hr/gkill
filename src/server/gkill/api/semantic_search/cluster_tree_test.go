package semantic_search

import (
	"context"
	"math/rand/v2"
	"slices"
	"testing"
)

const testClusterDim = 16

// topicVector は、番号の軸の近くに散らばるベクトル。どれにも共通の偏りを足す（今の文のモデルと同じ癖）。
func topicVector(random *rand.Rand, topic int) []float32 {
	vector := make([]float32, testClusterDim)
	for d := range vector {
		vector[d] = float32(random.NormFloat64()) * 0.05
	}
	vector[topic] += 1
	vector[testClusterDim-1] += 2
	normalize(vector)
	return vector
}

func clusterInputOf(sizes []int) (clusterInput, []int) {
	random := rand.New(rand.NewPCG(1, 2))
	input, topics := clusterInput{dim: testClusterDim}, []int{}
	for topic, size := range sizes {
		for range size {
			input.vectors = append(input.vectors, topicVector(random, topic)...)
			input.weights = append(input.weights, 1)
			topics = append(topics, topic)
		}
	}
	return input, topics
}

// 大きさの違う話題が、それぞれ別のまとまりになる。小さな話題も大きな話題に吸い込まれない。
func TestClusterLeavesSeparatesTopics(t *testing.T) {
	input, topics := clusterInputOf([]int{300, 120, 40, 12})
	leaves, err := buildClusterLeaves(context.Background(), input, input.count(), maxLeafClusters, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	assigned := make([]int32, input.count())
	centered := clusterInput{vectors: make([]float32, len(input.vectors)), dim: input.dim, weights: input.weights}
	for i := range input.count() {
		centerVector(centered.vector(i), input.vector(i), leaves.mean)
	}
	if err := nearestClusters(context.Background(), centered, leaves.centers, assigned, make([]float32, input.count())); err != nil {
		t.Fatal(err)
	}
	topicOf := map[int32]int{}
	for i, leaf := range assigned {
		if topic, exist := topicOf[leaf]; exist && topic != topics[i] {
			t.Fatalf("まとまり %d に、話題 %d と %d が混ざっている", leaf, topic, topics[i])
		}
		topicOf[leaf] = topics[i]
	}

	again, err := buildClusterLeaves(context.Background(), input, input.count(), maxLeafClusters, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(leaves.centers, again.centers) {
		t.Error("同じものを分けたのに、結果が違う")
	}
}

func TestClusterLeavesLeavesFarVectorsUnassigned(t *testing.T) {
	input, _ := clusterInputOf([]int{200, 200})
	leaves, err := buildClusterLeaves(context.Background(), input, input.count(), maxLeafClusters, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	similarityOf := func(topic int) float32 {
		vector := topicVector(rand.New(rand.NewPCG(5, 6)), topic)
		centerVector(vector, slices.Clone(vector), leaves.mean)
		similarities := make([]float32, 1)
		nearestInBatch(clusterInput{vectors: vector, dim: testClusterDim}, leaves.centers, nil, similarities)
		return similarities[0]
	}
	if similarityOf(0) < leaves.minSimilarity {
		t.Error("話題の中のものが未分類になる")
	}
	if similarityOf(7) >= leaves.minSimilarity {
		t.Error("どの話題とも違うものが、無理に入れられる")
	}
}

// 似たものの多い候補から、違うものを混ぜて選ぶ。0 なら関連の高い順のまま。
func TestSelectDiverse(t *testing.T) {
	relevance := []float64{1, 0.99, 0.98, 0.7}
	similarity := func(a, b int) float64 {
		if a < 3 && b < 3 {
			return 0.99
		}
		return 0.1
	}
	if got := selectDiverse(relevance, similarity, 0, 3); !slices.Equal(got, []int{0, 1, 2}) {
		t.Errorf("多様性 0 = %v", got)
	}
	if got := selectDiverse(relevance, similarity, 0.7, 2); !slices.Equal(got, []int{0, 3}) {
		t.Errorf("多様性 0.7 = %v", got)
	}
	if got := selectDiverse(relevance, similarity, 1, 10); len(got) != 4 {
		t.Errorf("候補より多く頼んだとき = %v", got)
	}
}

// 少ない数を多めに分けると、1つの話題が小さく割れる。割れた分を戻した後も、同じ話題の仲間が未分類にならないこと。並び順にもよらない。
func TestClusterLeavesKeepsMembersOfSmallTopics(t *testing.T) {
	input, _ := clusterInputOf([]int{6, 6})
	random := rand.New(rand.NewPCG(3, 4))
	for range 50 {
		random.Shuffle(input.count(), func(a, b int) {
			for d := range input.dim {
				input.vector(a)[d], input.vector(b)[d] = input.vector(b)[d], input.vector(a)[d]
			}
		})
		leaves, err := buildClusterLeaves(t.Context(), input, input.count(), maxLeafClusters, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if leaves.count() != 2 {
			t.Fatalf("概念の数 = %d, want 2", leaves.count())
		}
		vector, similarity := make([]float32, input.dim), make([]float32, 1)
		for i := range input.count() {
			centerVector(vector, input.vector(i), leaves.mean)
			nearestInBatch(clusterInput{vectors: vector, dim: input.dim}, leaves.centers, nil, similarity)
			if similarity[0] < leaves.minSimilarity {
				t.Fatalf("未分類になった: 近さ %v 境目 %v", similarity[0], leaves.minSimilarity)
			}
		}
	}
}
