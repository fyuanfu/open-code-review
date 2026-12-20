// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package example.notes

interface Search { fun query(text: String, done: (List<String>) -> Unit) }
class Editor(private val search: Search) {
    private var generation = 0
    var results = listOf<String>()
    fun load(text: String) {
        val request = ++generation
        search.query(text.trim()) { if (request == generation) results = it }
    }
}
