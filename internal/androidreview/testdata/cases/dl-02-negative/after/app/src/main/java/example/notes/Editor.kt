// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package example.notes

class Editor(private val drafts: DraftStore) {
    var text = drafts.read()
    fun edit(value: String) {
        val normalized = value.trimEnd()
        drafts.write(normalized)
        text = normalized
    }
}
