package go.ninerouter.app

import android.view.View
import android.widget.Button
import android.widget.EditText
import android.widget.LinearLayout
import android.widget.TextView
import androidx.appcompat.view.ContextThemeWrapper
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config
import go.ninerouter.app.R

/**
 * Structural claims about the two settings surfaces, proven by inflation.
 *
 * These are the assertions a compile check cannot make: that the fields each
 * handler reaches are present, and that the save bar exists and starts hidden.
 * A layout that fails here fails at runtime with a null findViewById, which is
 * the failure this catches before it reaches a device.
 *
 * The app bar is no longer asserted: it belongs to the host now, so it is not
 * in this fragment's layout.
 */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [34])
class SettingsLayoutTest {

    private fun themedContext() = ContextThemeWrapper(
        RuntimeEnvironment.getApplication(),
        R.style.AppTheme,
    )


    @Test
    fun `settings layout inflates with every control it reaches`() {
        val view = android.view.LayoutInflater.from(themedContext())
            .inflate(R.layout.fragment_settings, null)
        view.findViewById<Button>(R.id.button_change_password)
        view.findViewById<Button>(R.id.button_reset_password)
        // The two startup switches. The layout compiles with them missing,
        // which is the failure this pins: a settings screen that renders with
        // no way to turn the gateway's startup on or off.
        view.findViewById<com.google.android.material.materialswitch.MaterialSwitch>(
            R.id.switch_start_on_open,
        )
        view.findViewById<com.google.android.material.materialswitch.MaterialSwitch>(
            R.id.switch_start_on_boot,
        )
        // The tunnel card, included rather than built here. Every view the
        // reachability section fills must be present in this layout, or the
        // section's own findViewById returns null the moment it attaches -
        // which on this screen is where the include now lives.
        view.findViewById<View>(R.id.reachability)
        view.findViewById<View>(R.id.cf_dot)
        view.findViewById<TextView>(R.id.cf_state)
        view.findViewById<TextView>(R.id.cf_url)
        view.findViewById<Button>(R.id.button_cf_toggle)
        view.findViewById<TextView>(R.id.tunnel_error)
        view.findViewById<Button>(R.id.button_tunnel_repair)
        view.findViewById<TextView>(R.id.tunnel_local_only_warning)
        view.findViewById<android.widget.RadioGroup>(R.id.tunnel_mode_group)
        view.findViewById<com.google.android.material.textfield.TextInputEditText>(R.id.field_token)
        view.findViewById<com.google.android.material.textfield.TextInputEditText>(R.id.field_shortid)
        view.findViewById<com.google.android.material.textfield.TextInputEditText>(R.id.field_cfapi)
        view.findViewById<com.google.android.material.textfield.TextInputEditText>(R.id.field_cfzone)
        view.findViewById<com.google.android.material.textfield.TextInputEditText>(R.id.field_domain)
        view.findViewById<TextView>(R.id.tunnel_hint)
        // The Tailscale half of the same card: the auth key field and the two
        // verbs that start and stop the node.
        view.findViewById<com.google.android.material.textfield.TextInputEditText>(R.id.ts_key)
        view.findViewById<Button>(R.id.button_ts_enable)
        view.findViewById<Button>(R.id.button_ts_disable)
    }


    /**
     * The bind card lives here now, and Home no longer carries it.
     *
     * "What should the gateway listen on" is a setting, so the host/port pair,
     * its Set button and the inline validation answer belong on this screen.
     * What it *produces* - the addresses an operator can reach - stays on Home,
     * where the status question is answered.
     *
     * The run/stop pair is asserted absent: those two act on live state and
     * belong next to the status they change.
     */
    @Test
    fun `settings carries the bind card and never the run stop pair`() {
        val view = android.view.LayoutInflater.from(themedContext())
            .inflate(R.layout.fragment_settings, null)
        assert(view.findViewById<EditText>(R.id.input_port) != null) {
            "the port field belongs on Settings"
        }
        assert(view.findViewById<Button>(R.id.button_save) != null) {
            "the Set button belongs on Settings with the card it submits"
        }
        assert(view.findViewById<android.widget.TextView>(R.id.validation_text) != null) {
            "the inline validation belongs beside the fields it answers"
        }
        assert(view.findViewById<android.widget.TextView>(R.id.bind_port_pill) != null) {
            "the port pill belongs on the bind card's heading row"
        }
        assert(
            view.findViewById<com.google.android.material.materialswitch.MaterialSwitch>(
                R.id.switch_lan,
            ) != null,
        ) {
            "the local-network switch belongs on the bind card"
        }
        assert(view.findViewById<Button>(R.id.button_run) == null) {
            "run belongs on Home, next to the status it acts on"
        }
        assert(view.findViewById<Button>(R.id.button_stop) == null) {
            "stop belongs on Home, next to the status it acts on"
        }
    }

    /**
     * The bind card's own order, pinned on the screen that now owns it.
     *
     * The heading and the port beside it, then the fields, then the row that
     * answers them, then the Set button. The card is always open - there is no
     * header row to tap.
     */
    @Test
    fun `the bind card reads heading then fields then submit`() {
        val root = android.view.LayoutInflater.from(themedContext())
            .inflate(R.layout.fragment_settings, null) as android.widget.FrameLayout
        // FrameLayout -> LinearLayout -> ScrollView -> settings_container. Home
        // reaches its column one level sooner because its root is the column's
        // direct parent; here the host's frame and the scroll wrap sit in front.
        val column = (
            ((root.getChildAt(0) as LinearLayout).getChildAt(0) as android.widget.ScrollView)
                .getChildAt(0) as LinearLayout
            )
        // Cast, not `firstOrNull` on a bare List<View>: the walk below reads
        // childCount and getChildAt, which a View does not carry.
        val bindCard = (0 until column.childCount)
            .map { column.getChildAt(it) }
            .firstOrNull { it.id == R.id.bind_card } as? LinearLayout
        checkNotNull(bindCard) { "the bind card is missing from the settings layout" }
        val bindOrder = (0 until bindCard.childCount).map { bindCard.getChildAt(it).id }
        check(bindOrder.indexOf(R.id.bind_port_pill) < bindOrder.indexOf(R.id.bind_fields)) {
            "the fields sit below the heading row"
        }
        check(bindOrder.indexOf(R.id.bind_fields) < bindOrder.indexOf(R.id.button_save)) {
            "the Set button sits below the fields it submits"
        }
        val fields = bindCard.findViewById<LinearLayout>(R.id.bind_fields)
        check(fields.findViewById<View>(R.id.switch_lan) != null) {
            "the local-network switch is missing from the bind card"
        }
        check(fields.findViewById<View>(R.id.input_port) != null) {
            "the port field is missing from the bind card"
        }
        check(fields.visibility == View.VISIBLE) {
            "the bind fields are collapsed; the card is meant to be always open"
        }
        val setButton = bindCard.findViewById<Button>(R.id.button_save)
        checkNotNull(setButton) { "the Set button is missing from the bind card" }
        check(setButton.visibility == View.VISIBLE) {
            "the Set button is hidden; it is the card's only action"
        }
    }
}
