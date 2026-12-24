import type { Kyou } from "@/classes/datas/kyou";
import type DnotePredicate from "../dnote-predicate";

export default class LantanaMoodGreaterThanPredicate implements DnotePredicate {
    private lantana_mood_greater_than_target: number
    constructor(lantana_mood_greater_than_target: number) {
        this.lantana_mood_greater_than_target = lantana_mood_greater_than_target
    }
    static from_json(json: Record<string, unknown>): DnotePredicate {
        const lantana_mood_greater_than_target = json.value as number
        return new LantanaMoodGreaterThanPredicate(lantana_mood_greater_than_target)
    }
    async is_match(loaded_kyou: Kyou, _: Kyou | null): Promise<boolean> {
        const lantana_mood = loaded_kyou.typed_lantana?.mood
        if (lantana_mood !== undefined && lantana_mood !== null) {
            if (lantana_mood.valueOf() >= this.lantana_mood_greater_than_target) {
                return true
            }
        }
        return false
    }
    predicate_struct_to_json(): Record<string, unknown> {
        return {
            type: "LantanaMoodGreaterThanPredicate",
            value: this.lantana_mood_greater_than_target,
        }
    }
}