'use strict'

import { GkillAPIResponse } from '../gkill-api-response'

/** すぐには止まらない（作り終えた分を保存してから終わる）。止まったかは get_semantic_status で見る */
export class StopSemanticCacheResponse extends GkillAPIResponse { }
