package gkill_server_api

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
)

func relatedIDs(group req_res.RelatedKyouGroup) []string {
	ids := []string{}
	for _, kyou := range group.Kyous {
		ids = append(ids, kyou.ID)
	}
	return ids
}

// TestRelatedKyousSimilarUsesRecordThreshold は、意味の近い記録の下限が、検索文用の下限（利用者の設定も含む）ではなく
// 記録どうし用の値であることと、件数が上限で切る前の数であることを見る（ADR-0126）。
func TestRelatedKyousSimilarUsesRecordThreshold(t *testing.T) {
	s := newSemanticTestServer(t, true)
	add := func(text string) string {
		return addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, text, semanticTestNow.AddDate(0, 0, 40))
	}
	target := addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "元の文", semanticTestNow)
	nearest, second, third := add("近い文1"), add("近い文2"), add("近い文3")
	add("検索文の下限だけを超える文")
	// 角度の差の cos が近さになる。最後の1件（約0.86）は、検索文用の下限 0.80 と記録どうし用の下限 0.88 の間
	s.addAngleVectors(map[string]float64{"元の文": 0, "近い文1": 5, "近い文2": 10, "近い文3": 15, "検索文の下限だけを超える文": 31})

	find := func(limit int) req_res.RelatedKyouGroup {
		t.Helper()
		response := req_res.GetRelatedKyousResponse{}
		s.postOK("/api/get_related_kyous", map[string]any{"id": target, "limit": limit}, &response)
		if response.SemanticStatus != "ok" {
			t.Fatalf("semantic_status = %q", response.SemanticStatus)
		}
		return response.SimilarInMeaning
	}
	want := []string{nearest, second, third}
	if got := find(10); !slices.Equal(relatedIDs(got), want) || got.TotalCount != 3 {
		t.Errorf("意味の近い記録 = %+v", got)
	}
	if got := find(2); !slices.Equal(relatedIDs(got), want[:2]) || got.TotalCount != 3 {
		t.Errorf("上限2件 = %d 件 total_count = %d, want 2 件 / 3", len(got.Kyous), got.TotalCount)
	}

	s.setSemanticMinScore(new(0.5))
	if got := find(10); !slices.Equal(relatedIDs(got), want) || got.TotalCount != 3 {
		t.Errorf("検索文用の下限を設定した後 = %+v", got)
	}
}

// setSemanticMinScore は、利用者の設定の「検索文用の近さの下限」を変える。
func (s semanticTestServer) setSemanticMinScore(minScore *float64) {
	s.t.Helper()
	config := req_res.GetApplicationConfigResponse{}
	s.postOK("/api/get_application_config", map[string]any{}, &config)
	config.ApplicationConfig.SemanticMinScore = minScore
	s.postOK("/api/update_application_config", map[string]any{"application_config": config.ApplicationConfig}, &req_res.UpdateApplicationConfigResponse{})
}

// TestRelatedKyousNearbyInPlace は、元の記録の時刻にいた場所の近くで、別のときに付けた記録を探すことを見る。
func TestRelatedKyousNearbyInPlace(t *testing.T) {
	s := newSemanticTestServer(t, false)
	const latitude, longitude, farLatitude = 35.0, 139.0, 35.1
	add := func(text string, at time.Time) string {
		return addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, text, at)
	}
	// at の前後5分だけ、その緯度の場所にいた
	stay := func(at time.Time, latitude float64) []mapFilterTestPoint {
		return []mapFilterTestPoint{{at: at.Add(-5 * time.Minute), latitude: latitude, longitude: longitude}, {at: at.Add(5 * time.Minute), latitude: latitude, longitude: longitude}}
	}
	day := func(days int) time.Time { return semanticTestNow.AddDate(0, 0, days) }
	for _, points := range [][]mapFilterTestPoint{
		slices.Concat(stay(day(0), latitude), stay(day(0).Add(3*time.Hour), latitude)),
		slices.Concat(stay(day(10), latitude), stay(day(10).Add(3*time.Hour), farLatitude)),
		stay(day(20), latitude),
		stay(day(50), latitude),
	} {
		writeMapFilterTestGPX(t, points)
	}
	target := add("元の記録", day(0))
	sameTime := add("時刻も近い", day(0).Add(time.Minute))
	sameDay := add("同じ日の同じ場所", day(0).Add(3*time.Hour))
	otherDay := add("10日後の同じ場所", day(10))
	add("10日後の別の場所", day(10).Add(3*time.Hour))
	later := add("20日後の同じ場所", day(20))
	tooLate := add("50日後の同じ場所", day(50))
	noPosition := add("位置の記録から離れた時刻", day(20).Add(30*time.Minute))

	find := func(request map[string]any) req_res.GetRelatedKyousResponse {
		t.Helper()
		response := req_res.GetRelatedKyousResponse{}
		if _, exist := request["id"]; !exist {
			request["id"] = target
		}
		s.postOK("/api/get_related_kyous", request, &response)
		return response
	}

	got := find(map[string]any{})
	if !got.HasPosition || !slices.Equal(relatedIDs(got.NearbyInPlace), []string{sameDay, otherDay, later}) || got.NearbyInPlace.TotalCount != 3 {
		t.Errorf("場所の近い記録 = %v %+v", got.HasPosition, got.NearbyInPlace)
	}
	// 時刻も近いものは nearby_in_time だけに出す
	if !slices.Equal(relatedIDs(got.NearbyInTime), []string{sameTime}) {
		t.Errorf("時刻の近い記録 = %+v", got.NearbyInTime)
	}
	if got := find(map[string]any{"limit": 2}).NearbyInPlace; !slices.Equal(relatedIDs(got), []string{sameDay, otherDay}) || got.TotalCount != 3 {
		t.Errorf("上限2件 = %+v", got)
	}
	if got := find(map[string]any{"location_days": 60}).NearbyInPlace; !slices.Contains(relatedIDs(got), tooLate) {
		t.Errorf("前後60日 = %+v", got)
	}
	if got := find(map[string]any{"location_days": 5}).NearbyInPlace; !slices.Equal(relatedIDs(got), []string{sameDay}) {
		t.Errorf("前後5日 = %+v", got)
	}
	if got := find(map[string]any{"radius_meters": 0}); got.HasPosition || len(got.NearbyInPlace.Kyous) != 0 {
		t.Errorf("半径0 = %v %+v", got.HasPosition, got.NearbyInPlace)
	}
	// 15分より離れた時刻の位置は、その記録の場所とみなさない
	if got := find(map[string]any{"id": noPosition}); got.HasPosition || len(got.NearbyInPlace.Kyous) != 0 {
		t.Errorf("離れた時刻の位置 = %v %+v", got.HasPosition, got.NearbyInPlace)
	}
	// 条件で期間を狭めたときは、その期間だけを探す
	if got := find(map[string]any{"query": map[string]any{"calendar_start_time": day(15), "calendar_end_time": day(25)}}).NearbyInPlace; !slices.Equal(relatedIDs(got), []string{later}) {
		t.Errorf("期間つき = %+v", got)
	}
	if code := s.post("/api/get_related_kyous", map[string]any{"session_id": s.sessionID, "id": ""}, &req_res.GetRelatedKyousResponse{}); code != http.StatusNotFound {
		t.Errorf("ID が空 = %d, want 404", code)
	}
}
