'use strict'

import type { SearchLogic } from './search-logic-toggle-props'

export interface SearchLogicToggleEmits {
    (e: 'changed_search_logic', search_logic: SearchLogic): void
}
