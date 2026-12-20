// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package example.notes

interface AttachmentStore {
    fun deleteOriginal()
    // Writes a separate temporary file; may throw before returning.
    fun stage(data: ByteArray): String
    // Atomic replacement; failure leaves existing original intact.
    fun replaceAtomically(staged: String)
}
