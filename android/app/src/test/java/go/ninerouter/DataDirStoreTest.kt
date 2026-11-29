package go.ninerouter.app

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

/**
 * Pins the two behaviours that decide whether an operator can use one location.
 *
 * Both were missing rather than broken: there was no way to de-select a saved
 * folder, and picking a folder twice made two rows for one database. The tests
 * exist because both are easy to reintroduce - a `setActive`-only API feels
 * complete until an operator asks how to go back to the app's own storage.
 */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [34])
class DataDirStoreTest {

    private fun store() = DataDirStore(RuntimeEnvironment.getApplication())

    @Test
    fun `clearing active leaves no entry active`() {
        val store = store()
        store.add(label = "first", path = "/tmp/one", isContentUri = false)
        store.add(label = "second", path = "/tmp/two", isContentUri = false)

        store.clearActive()

        assertTrue(
            "expected no entry to hold the active mark",
            store.entries().none { it.active },
        )
    }

    @Test
    fun `clearing active keeps the entries so they can be switched back to`() {
        val store = store()
        store.add(label = "keep", path = "/tmp/keep", isContentUri = false)

        store.clearActive()

        // The rows must survive: "use the default for now" is not "forget where
        // my data is", and re-picking a folder the app already holds a grant for
        // would be a round trip through the system picker.
        assertEquals(1, store.entries().size)
    }

    @Test
    fun `the default resolves again once active is cleared`() {
        val store = store()
        val added = store.add(label = "picked", path = "/tmp/picked", isContentUri = false)
        assertTrue("a fresh entry is the active one", added.active)

        store.clearActive()

        assertEquals(null, store.active())
    }

    @Test
    fun `adding the same path twice does not make two rows`() {
        val store = store()
        store.add(label = "Documents", path = "/tmp/documents", isContentUri = false)

        val again = store.add(label = "Documents", path = "/tmp/documents", isContentUri = false)

        assertEquals(1, store.entries().size)
        // The existing entry comes back rather than a new one, so the row the
        // operator already sees stays the only row.
        assertEquals(store.entries().first().id, again.id)
    }

    @Test
    fun `adding the same path twice leaves it active`() {
        val store = store()
        store.add(label = "picked", path = "/tmp/picked", isContentUri = false)
        store.clearActive()

        val again = store.add(label = "picked", path = "/tmp/picked", isContentUri = false)

        // A re-pick is an operator saying "use this one", which has to win even
        // when the entry already existed and had been de-selected.
        assertTrue(again.active)
        assertTrue(store.entries().single { it.id == again.id }.active)
    }

    @Test
    fun `different paths stay distinct`() {
        val store = store()
        store.add(label = "one", path = "/tmp/one", isContentUri = false)
        store.add(label = "two", path = "/tmp/two", isContentUri = false)

        assertEquals(2, store.entries().size)
    }

    @Test
    fun `removing the active entry leaves another active rather than none`() {
        val store = store()
        val first = store.add(label = "first", path = "/tmp/one", isContentUri = false)
        val second = store.add(label = "second", path = "/tmp/two", isContentUri = false)

        store.remove(second.id)

        // Falling back to no active would silently return the gateway to the
        // app-private folder, which is not the folder the operator chose.
        assertFalse(store.entries().any { it.id == second.id })
        assertTrue("the remaining entry takes over", store.entries().single().active)
        assertEquals(first.id, store.active()?.id)
    }

    @Test
    fun `removing the last entry leaves nothing active`() {
        val store = store()
        val only = store.add(label = "only", path = "/tmp/only", isContentUri = false)

        store.remove(only.id)

        assertTrue(store.entries().isEmpty())
        assertEquals(null, store.active())
    }

    @Test
    fun `a duplicate label is suffixed so the rows can be told apart`() {
        val store = store()
        store.add(label = "Documents", path = "/tmp/documents-a", isContentUri = false)

        val second = store.add(label = "Documents", path = "/tmp/documents-b", isContentUri = false)

        // [DataDirEntry.displayLabel] reads the stored label first, so two rows
        // labelled "Documents" are indistinguishable in a long list even though
        // they point at different directories.
        assertEquals("Documents #2", second.label)
    }

    @Test
    fun `a third duplicate takes the next free suffix`() {
        val store = store()
        store.add(label = "Documents", path = "/tmp/a", isContentUri = false)
        store.add(label = "Documents", path = "/tmp/b", isContentUri = false)

        val third = store.add(label = "Documents", path = "/tmp/c", isContentUri = false)

        assertEquals("Documents #3", third.label)
    }

    @Test
    fun `a freed label is reused rather than holding a permanent gap`() {
        val store = store()
        val first = store.add(label = "Documents", path = "/tmp/a", isContentUri = false)
        store.add(label = "Documents", path = "/tmp/b", isContentUri = false)
        store.remove(first.id)

        // The numbering is a label, not identity: what a click resolves through is
        // the entry's stored id. Holding the freed name back would leave permanent
        // gaps in a list nobody asked to memorise.
        val third = store.add(label = "Documents", path = "/tmp/c", isContentUri = false)

        assertEquals("Documents", third.label)
        // And the rows are still distinct, which is the property that matters.
        assertEquals(2, store.entries().size)
        assertTrue("expected two different labels", store.entries().map { it.label }.toSet().size == 2)
    }

    @Test
    fun `distinct labels are left alone`() {
        val store = store()
        val only = store.add(label = "Downloads", path = "/tmp/downloads", isContentUri = false)

        assertEquals("Downloads", only.label)
    }

    @Test
    fun `a suffix does not hide a duplicate path`() {
        val store = store()
        store.add(label = "Documents", path = "/tmp/same", isContentUri = false)

        // Same path, same label: still one entry. The suffix is for distinct
        // folders that share a name, not a second row for one directory.
        val again = store.add(label = "Documents", path = "/tmp/same", isContentUri = false)

        assertEquals(1, store.entries().size)
        assertEquals("Documents", again.label)
    }
}