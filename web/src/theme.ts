import { createTheme, rem, type CSSVariablesResolver } from "@mantine/core";
import css from "./ui/theme.module.css";

export const theme = createTheme({
  respectReducedMotion: true,
  cursorType: "pointer",
  fontFamily: '"Geist Variable", system-ui, sans-serif',
  fontFamilyMonospace: '"Geist Mono Variable", ui-monospace, monospace',
  fontSizes: { xs: rem(12), sm: rem(13), md: rem(14), lg: rem(16), xl: rem(18) },
  spacing: { xs: rem(4), sm: rem(8), md: rem(12), lg: rem(20), xl: rem(32) },
  radius: { xs: rem(4), sm: rem(6), md: rem(8), lg: rem(8), xl: rem(8) },
  defaultRadius: "sm",
  headings: {
    fontWeight: "600",
    sizes: {
      h1: { fontSize: rem(20), lineHeight: "1.3" },
      h2: { fontSize: rem(14), lineHeight: "1.4" },
      h3: { fontSize: rem(13), lineHeight: "1.4" },
    },
  },
  primaryColor: "violet",
  // White text on this shade passes contrast in both schemes.
  primaryShade: 6,
  colors: {
    dark: [
      "#c9cdd4",
      "#a6acb8",
      "#6e7585",
      "#454d5e",
      "#2a3040",
      "#1c2130",
      "#121521",
      "#0c0f18",
      "#06080f",
      "#040610",
    ],
    violet: [
      "#f5f3ff",
      "#ede9fe",
      "#ddd6fe",
      "#c4b5fd",
      "#a78bfa",
      "#8b5cf6",
      "#7c3aed",
      "#6d28d9",
      "#5b21b6",
      "#4c1d95",
    ],
  },
  components: {
    Autocomplete: { defaultProps: { size: "xs" }, classNames: { dropdown: css.dropdown, option: css.option } },
    NumberInput: { defaultProps: { size: "xs" } },
    ActionIcon: { defaultProps: { variant: "subtle", color: "gray" }, classNames: { root: css.actionIcon } },
    Button: { defaultProps: { size: "xs" }, classNames: { root: css.button, loader: css.buttonLoader } },
    Drawer: {
      defaultProps: { overlayProps: { backgroundOpacity: 0.45 } },
      classNames: { content: css.floating, header: css.floatingHeader, title: css.floatingTitle },
    },
    Input: { classNames: { input: css.input } },
    InputWrapper: { classNames: { label: css.label, description: css.hint, error: css.fieldError } },
    Loader: { defaultProps: { type: "dots", size: "sm" } },
    Menu: { classNames: { dropdown: css.dropdown, item: css.option } },
    Popover: { classNames: { dropdown: css.dropdown } },
    Modal: {
      defaultProps: { size: 440, centered: true, overlayProps: { blur: 4, backgroundOpacity: 0.5 } },
      classNames: { content: css.floating, header: css.floatingHeader, title: css.floatingTitle, body: css.modalBody },
    },
    SegmentedControl: {
      defaultProps: { size: "xs", withItemsBorders: false },
      classNames: { root: css.segmented, indicator: css.segmentedIndicator, label: css.segmentedLabel },
    },
    Checkbox: { defaultProps: { size: "xs" } },
    Select: { defaultProps: { size: "xs" }, classNames: { dropdown: css.dropdown, option: css.option } },
    Switch: { defaultProps: { size: "sm", withThumbIndicator: false }, classNames: { track: css.track } },
    Tabs: { classNames: { list: css.tabs, tab: css.tab } },
    TextInput: { defaultProps: { size: "xs" } },
    TagsInput: { defaultProps: { size: "xs" }, classNames: { dropdown: css.dropdown, option: css.option, pill: css.pill } },
    Tooltip: { classNames: { tooltip: css.tooltip } },
  },
});

/** Points the library's own colours at the client's tokens, so an unstyled component already looks like the rest. */
export const themeVariables: CSSVariablesResolver = () => {
  const colors = {
    "--mantine-color-text": "var(--ui-text)",
    "--mantine-color-body": "var(--ui-bg-raised)",
    "--mantine-color-dimmed": "var(--ui-text-secondary)",
    "--mantine-color-placeholder": "var(--ui-text-tertiary)",
    "--mantine-color-anchor": "var(--ui-accent)",
    "--mantine-color-default": "var(--ui-bg-control)",
    "--mantine-color-default-hover": "var(--ui-hover)",
    "--mantine-color-default-color": "var(--ui-text)",
    "--mantine-color-default-border": "var(--ui-border-strong)",
    "--mantine-color-red-text": "var(--ui-tone-error)",
    "--mantine-color-error": "var(--ui-tone-error)",
    // The only user of this shade is a red menu item; the library's own is too pale to read.
    "--mantine-color-red-6": "var(--ui-tone-error)",
  };
  return { variables: {}, light: colors, dark: colors };
};
