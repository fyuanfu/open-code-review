// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package example.notes

interface Suggestions { fun fetch(id: String, done: (String) -> Unit) }
class Editor(private val service: Suggestions) {
    var selected = "a"
    val suggestions = mutableMapOf<String, String>()
    fun load() {
        val id = selected
        service.fetch(id) { suggestions[selected] = it.trim() }
    }
}
