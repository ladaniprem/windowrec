import fs from "node:fs/promises";
import { globalShortcut } from "electron";
import { type ShortcutBinding } from "../src/lib/shortcuts";
import { SHORTCUTS_FILE } from "./ipc/handlers";

const DEFAULT_OPEN_APP_BINDING: ShortcutBinding = { key: "r", ctrl: true, shift: true };
const DEFAULT_TOGGLE_BAR_BINDING: ShortcutBinding = { key: "h", ctrl: true, shift: true };

/** The two shortcuts that work while another app is focused. */
type GlobalShortcutAction = "openApp" | "toggleBar";

// Maps KeyboardEvent.key values to Electron accelerator key names
const KEY_TO_ACCELERATOR: Record<string, string> = {
	" ": "Space",
	"+": "Plus",
	"-": "numsub",
	"*": "nummult",
	"/": "numdiv",
	arrowup: "Up",
	arrowdown: "Down",
	arrowleft: "Left",
	arrowright: "Right",
	escape: "Escape",
	enter: "Return",
	backspace: "Backspace",
	delete: "Delete",
	tab: "Tab",
};

function bindingToAccelerator(binding: ShortcutBinding): string {
	const parts: string[] = [];
	if (binding.ctrl) parts.push("CommandOrControl");
	if (binding.shift) parts.push("Shift");
	if (binding.alt) parts.push("Alt");

	const keyLower = binding.key.toLowerCase();
	const acceleratorKey = KEY_TO_ACCELERATOR[keyLower] ?? binding.key.toUpperCase();
	parts.push(acceleratorKey);

	return parts.join("+");
}

const currentAccelerators: Partial<Record<GlobalShortcutAction, string>> = {};
const triggers: Partial<Record<GlobalShortcutAction, () => void>> = {};
/**
 * False once a failed registration showed that this session grants no global shortcut
 * at all, as on GNOME Wayland: there `Ctrl+Shift+R` failed at every launch and every
 * Save of the shortcuts dialog with it, so no binding could ever be changed.
 */
let globalShortcutsGranted = true;

/**
 * Whether the session grants global shortcuts at all, asked only once a registration
 * failed: a key nothing uses, so a refusal of it means "none", not "this one is taken".
 */
function sessionGrantsGlobalShortcuts(): boolean {
	const probe = "CommandOrControl+Alt+Shift+F24";
	if (!globalShortcut.register(probe, () => undefined)) {
		return false;
	}
	globalShortcut.unregister(probe);
	return true;
}

/** Whether global shortcuts can be registered in this session. */
export function isGlobalShortcutAvailable(): boolean {
	return globalShortcutsGranted;
}

/**
 * Registers one global shortcut. False means the key is taken and the user should pick
 * another; a session that grants no global shortcut returns true, since no key would do.
 */
function registerGlobalShortcut(
	action: GlobalShortcutAction,
	binding: ShortcutBinding,
	onTrigger: () => void,
): boolean {
	const accelerator = bindingToAccelerator(binding);
	triggers[action] = onTrigger;

	if (!globalShortcutsGranted || accelerator === currentAccelerators[action]) {
		return true;
	}

	// Register the new shortcut before unregistering the old, so a failure leaves the old binding intact
	const success = globalShortcut.register(accelerator, () => {
		triggers[action]?.();
	});

	if (success) {
		const previous = currentAccelerators[action];
		if (previous) {
			globalShortcut.unregister(previous);
		}
		currentAccelerators[action] = accelerator;
		console.log(`Global shortcut registered: ${accelerator} (${action})`);
		return true;
	}
	if (!currentAccelerators[action] && !sessionGrantsGlobalShortcuts()) {
		globalShortcutsGranted = false;
		console.warn(
			`This session grants no global shortcut; ${action} (${accelerator}) is unavailable.`,
		);
		return true;
	}
	console.warn(`Failed to register global shortcut: ${accelerator}`);
	return false;
}

/** Open App (default Ctrl+Shift+R). False means the key is taken. */
export function registerOpenAppShortcut(binding: ShortcutBinding, onTrigger: () => void): boolean {
	return registerGlobalShortcut("openApp", binding, onTrigger);
}

/** Show / hide the recording bar (default Ctrl+Shift+H). False means the key is taken. */
export function registerToggleBarShortcut(
	binding: ShortcutBinding,
	onTrigger: () => void,
): boolean {
	return registerGlobalShortcut("toggleBar", binding, onTrigger);
}

function resolveOpenAppBinding(saved: ShortcutBinding | undefined): ShortcutBinding {
	// Migrate the old Open App default (Ctrl+Shift+O) to Ctrl+Shift+R.
	if (saved && saved.key.toLowerCase() === "o" && saved.ctrl && saved.shift && !saved.alt) {
		return DEFAULT_OPEN_APP_BINDING;
	}
	return saved ?? DEFAULT_OPEN_APP_BINDING;
}

export async function loadAndRegisterGlobalShortcut(
	onOpenApp: () => void,
	onToggleBar: () => void,
): Promise<void> {
	let saved: Record<string, ShortcutBinding | undefined> = {};
	try {
		saved = JSON.parse(await fs.readFile(SHORTCUTS_FILE, "utf-8"));
	} catch {
		// No saved shortcuts yet — both actions use their defaults.
	}
	registerOpenAppShortcut(resolveOpenAppBinding(saved.openApp), onOpenApp);
	registerToggleBarShortcut(saved.toggleBar ?? DEFAULT_TOGGLE_BAR_BINDING, onToggleBar);
}

export function unregisterAllGlobalShortcuts(): void {
	globalShortcut.unregisterAll();
}
