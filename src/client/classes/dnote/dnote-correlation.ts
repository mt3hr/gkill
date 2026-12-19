import type { Kyou } from "../datas/kyou"
import type DnoteAggregateTarget from "./dnote-aggregate-target"
import AggregateCountKyou from "./dnote-aggregate-target/aggregate-count-kyou"
import type DnotePredicate from "./dnote-predicate"
import AndPredicate from "./dnote-predicate/and-predicate"
import type DnoteTrendPoint from "./dnote-trend/dnote-trend-point"
import type { DnoteTrendGranularity } from "./dnote-trend/dnote-trend-types"
import { build_dnote_aggregate_target_from_json, build_dnote_predicate_from_json } from "./serialize/register-dictionary"

export type DnoteCorrelationMethod = "pearson" | "spearman"

/**
 * 日をまたぐ TimeIs をどのバケットへ計上するか。
 * split: 0:00 で区切って両方へ（トレンドグラフと同じ）
 * start / end: 分割せず、開始した／終了した側のバケットへ丸ごと
 */
export type DnoteTimeIsSpanPolicy = "split" | "start" | "end"

/** 相関グラフの1指標。トレンドグラフ1本ぶんと同じ「条件＋集計対象」を持つ */
export class DnoteCorrelationMetric {
    id = ""
    title = ""
    predicate: DnotePredicate = new AndPredicate([])
    aggregate_target: DnoteAggregateTarget = new AggregateCountKyou()
    /**
     * 記録が無いバケットを「0 の観測」として相関へ含める。
     * デフォルトではペアごとに除外されるため、購入や打刻のような疎なイベントは
     * 「あった日どうし」しか比べられず、「無かった日」との対比が消える。
     * 件数・合計の集計対象でだけ意味を持つ（平均の 0 は観測ではない）
     */
    missing_as_zero = false
    timeis_span_policy: DnoteTimeIsSpanPolicy = "split"
}

/**
 * 0 起点で描く（=記録が無ければ 0 と読める）集計対象かどうか。
 * missing_as_zero が有効なのはこの種類だけで、平均・時刻の 0 は観測値ではない
 */
export function is_zero_based_aggregate_type(type: unknown): boolean {
    return typeof type === "string" && (type.startsWith("AggregateCount") || type.startsWith("AggregateSum"))
}

/** 設定は手動で書き換えられるので、集計対象と合わない missing_as_zero はここで無視する */
export function is_missing_as_zero_effective(metric: DnoteCorrelationMetric): boolean {
    return metric.missing_as_zero && is_zero_based_aggregate_type(metric.aggregate_target.to_json().type)
}

/** 相関グラフの設定。粒度と時間ずれ(lag)は全指標で共通にする（指標ごとだと行列の意味が定まらない） */
export class DnoteCorrelationGraphQuery {
    id = ""
    title = ""
    granularity: DnoteTrendGranularity = "day"
    method: DnoteCorrelationMethod = "pearson"
    lag = 0
    metrics = new Array<DnoteCorrelationMetric>()
}

/** 散布図の1点。対応付けたバケットの両側を保持し、点から元のKyouへたどれるようにする */
export interface DnoteCorrelationPairPoint {
    row_bucket_key: string
    row_label: string
    column_bucket_key: string
    column_label: string
    x: number
    y: number
    x_value_string: string
    y_value_string: string
    row_match_kyous: Array<Kyou>
    column_match_kyous: Array<Kyou>
}

/** ヒートマップの1セル。算出できなかった場合は係数・p値・信頼区間がすべて null になる */
export interface DnoteCorrelationCell {
    row_metric_id: string
    column_metric_id: string
    coefficient: number | null
    p_value: number | null
    confidence_low: number | null
    confidence_high: number | null
    sample_size: number
    points: Array<DnoteCorrelationPairPoint>
}

export interface DnoteCorrelationResult {
    query: DnoteCorrelationGraphQuery
    series: Map<string, Array<DnoteTrendPoint>>
    cells: Array<Array<DnoteCorrelationCell>>
}

/**
 * ApplicationConfig に入っている JSON から設定を復元する。
 * 設定は手動で書き換えられるうえ、古いバージョンの設定も混ざるので、型が合わない値はすべてデフォルト値として扱う。
 */
export function parse_dnote_correlation_graph(json: Record<string, unknown>): DnoteCorrelationGraphQuery {
    const query = new DnoteCorrelationGraphQuery()
    query.id = typeof json.id === "string" ? json.id : ""
    query.title = typeof json.title === "string" ? json.title : ""
    query.granularity = json.granularity === "week" || json.granularity === "month" ? json.granularity : "day"
    query.method = json.method === "spearman" ? "spearman" : "pearson"
    query.lag = typeof json.lag === "number" && Number.isInteger(json.lag) ? json.lag : 0
    query.metrics = (Array.isArray(json.metrics) ? json.metrics : []).map(value => {
        const metric_json = value as Record<string, unknown>
        const metric = new DnoteCorrelationMetric()
        metric.id = typeof metric_json.id === "string" ? metric_json.id : ""
        metric.title = typeof metric_json.title === "string" ? metric_json.title : ""
        if (metric_json.predicate && typeof metric_json.predicate === "object") {
            metric.predicate = build_dnote_predicate_from_json(metric_json.predicate as Record<string, unknown>)
        }
        if (metric_json.aggregate_target && typeof metric_json.aggregate_target === "object") {
            metric.aggregate_target = build_dnote_aggregate_target_from_json(metric_json.aggregate_target as Record<string, unknown>)
        }
        metric.missing_as_zero = metric_json.missing_as_zero === true
        metric.timeis_span_policy = metric_json.timeis_span_policy === "start" || metric_json.timeis_span_policy === "end" ? metric_json.timeis_span_policy : "split"
        return metric
    })
    return query
}

export function serialize_dnote_correlation_graph(query: DnoteCorrelationGraphQuery): Record<string, unknown> {
    return {
        id: query.id,
        title: query.title,
        granularity: query.granularity,
        method: query.method,
        lag: query.lag,
        metrics: query.metrics.map(metric => ({
            id: metric.id,
            title: metric.title,
            predicate: metric.predicate.predicate_struct_to_json(),
            aggregate_target: metric.aggregate_target.to_json(),
            missing_as_zero: metric.missing_as_zero,
            timeis_span_policy: metric.timeis_span_policy,
        })),
    }
}

/**
 * JSON に変換して読み戻すことで複製する。条件・集計対象はクラスなので浅いコピーでは共有されてしまい、
 * 編集ダイアログでの変更が、キャンセルしても元の定義へ漏れる。
 */
export function clone_dnote_correlation_graph(query: DnoteCorrelationGraphQuery): DnoteCorrelationGraphQuery {
    return parse_dnote_correlation_graph(serialize_dnote_correlation_graph(query))
}
