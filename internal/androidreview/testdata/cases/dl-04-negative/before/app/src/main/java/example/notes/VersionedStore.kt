// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package example.notes

interface VersionedStore {
    // Atomic: writes only when revision equals expected, then increments it.
    fun compareAndSet(id: String, expected: Long, text: String): Boolean
    // Unconditional replacement of stored text.
    fun overwrite(id: String, text: String)
}
