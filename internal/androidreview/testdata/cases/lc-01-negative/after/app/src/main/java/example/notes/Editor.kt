// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package example.notes

interface PreviewService { fun fetch(done: (String) -> Unit) }
interface NoteView { fun showPreview(text: String) }
class NoteFragment(private val service: PreviewService) {
    private var binding: NoteView? = null
    fun onViewCreated(view: NoteView) { binding = view }
    fun onDestroyView() { binding = null }
    fun preview() {
        val target = binding ?: return
        service.fetch { text -> if (binding === target) target.showPreview(text.trim()) }
    }
}
