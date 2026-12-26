import moment from "moment"
import { FindKyouQuery } from "./find_query/find-kyou-query"
import { generate_playing_timeis_query } from "./find_query/generate-playing-timeis-query"
import { GkillAPI } from "./gkill-api"

// 実行中画面が使うplaying検索クエリを生成する（KFTLの/end系の対象検索はサーバ側 kftl_timeis.go が同じ条件で行う）。
// 基準時刻は現在時刻（fixed_timeが未来を指すときはfixed_time）の1秒後。
// サーバは秒単位で比べ、終了時刻と同じ秒も実行中に含める（打刻と同じ時刻に書いた記録へ、その打刻を付けるため）。
// 現在時刻のまま探すと、たったいま終了した打刻が一覧に残る。
// 検索条件の組み立ては generate_playing_timeis_query に委譲しており、
// ApplicationConfigのカスタム検索条件（playing_timeis_json_data）もそこで適用される。
export default function generate_get_playing_timeis_kyous_query(fixed_time: Date | null): FindKyouQuery {
    const base_time = Math.max(Date.now(), fixed_time?.getTime() ?? 0)
    const playing_time = moment(base_time).add(1, 'second').toDate()
    const application_config = GkillAPI.get_instance().get_saved_application_config()
    return generate_playing_timeis_query(application_config, playing_time)
}
