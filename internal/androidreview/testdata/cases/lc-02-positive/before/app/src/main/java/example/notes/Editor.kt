// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package example.notes

import android.app.Activity
import android.os.Bundle
class Editor : Activity() {
    var selectedTab = 0
    override fun onCreate(state: Bundle?) {
        super.onCreate(state)
        selectedTab = state?.getInt("tab") ?: 0
    }
    override fun onSaveInstanceState(out: Bundle) {
        out.putInt("tab", selectedTab)
        super.onSaveInstanceState(out)
    }
}
