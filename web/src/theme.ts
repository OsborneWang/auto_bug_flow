import type { GlobalThemeOverrides } from 'naive-ui'

export function getThemeOverrides(dark: boolean): GlobalThemeOverrides {
  const primary = dark ? '#818cf8' : '#6366f1'
  const primaryHover = dark ? '#a5b4fc' : '#4f46e5'
  const primaryPressed = dark ? '#6366f1' : '#4338ca'
  const overrides: any = {
    common: {
      primaryColor: primary,
      primaryColorHover: primaryHover,
      primaryColorPressed: primaryPressed,
      primaryColorSuppl: primaryHover,
      infoColor: '#0ea5e9',
      successColor: '#10b981',
      warningColor: '#f59e0b',
      errorColor: '#ef4444',
      borderRadius: '10px',
      borderRadiusSmall: '8px',
      fontFamily:
        '"Inter", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", system-ui, -apple-system, "Segoe UI", sans-serif',
      fontFamilyMono: '"JetBrains Mono", "SFMono-Regular", Menlo, Consolas, monospace',
      bodyColor: dark ? '#0b1020' : '#f4f6fb',
      cardColor: dark ? '#121a2e' : '#ffffff',
      modalColor: dark ? '#141d33' : '#ffffff',
      popoverColor: dark ? '#16203a' : '#ffffff',
      tableColor: dark ? '#121a2e' : '#ffffff',
      tableHeaderColor: dark ? '#17223c' : '#f8fafc',
      inputColor: dark ? '#0f1729' : '#ffffff',
      inputColorDisabled: dark ? '#151d30' : '#f1f5f9',
      borderColor: dark ? 'rgba(148,163,184,.22)' : 'rgba(15,23,42,.12)',
      dividerColor: dark ? 'rgba(148,163,184,.16)' : 'rgba(15,23,42,.08)',
      textColorBase: dark ? '#e6ebf5' : '#0f172a',
      textColor1: dark ? '#eef2fb' : '#0f172a',
      textColor2: dark ? '#c3cde0' : '#334155',
      textColor3: dark ? '#8d9bb5' : '#64748b',
      placeholderColor: dark ? '#64748b' : '#94a3b8',
      hoverColor: dark ? 'rgba(129,140,248,.12)' : 'rgba(99,102,241,.08)',
      boxShadow2: dark ? '0 12px 32px rgba(0,0,0,.45)' : '0 12px 32px rgba(15,23,42,.12)',
    },
    Button: {
      borderRadiusMedium: '10px',
      borderRadiusLarge: '12px',
      borderRadiusSmall: '8px',
      fontWeight: '600',
      fontWeightStrong: '700',
      paddingMedium: '0 16px',
      heightMedium: '36px',
    },
    Card: {
      borderRadius: '16px',
      paddingMedium: '20px 22px',
      titleFontSizeMedium: '15px',
      titleFontWeight: '700',
      borderColor: dark ? 'rgba(148,163,184,.16)' : 'rgba(15,23,42,.08)',
      color: dark ? '#121a2e' : '#ffffff',
    },
    Input: {
      borderRadius: '10px',
      heightMedium: '36px',
      color: dark ? '#0f1729' : '#ffffff',
      border: dark ? '1px solid rgba(148,163,184,.24)' : '1px solid rgba(15,23,42,.14)',
      borderHover: `1px solid ${primary}`,
      borderFocus: `1px solid ${primary}`,
      boxShadowFocus: `0 0 0 3px ${dark ? 'rgba(129,140,248,.22)' : 'rgba(99,102,241,.16)'}`,
    },
    InternalSelection: {
      borderRadius: '10px',
      heightMedium: '36px',
      color: dark ? '#0f1729' : '#ffffff',
      border: dark ? '1px solid rgba(148,163,184,.24)' : '1px solid rgba(15,23,42,.14)',
      borderHover: `1px solid ${primary}`,
      borderFocus: `1px solid ${primary}`,
      borderActive: `1px solid ${primary}`,
      boxShadowFocus: `0 0 0 3px ${dark ? 'rgba(129,140,248,.22)' : 'rgba(99,102,241,.16)'}`,
      boxShadowActive: `0 0 0 3px ${dark ? 'rgba(129,140,248,.22)' : 'rgba(99,102,241,.16)'}`,
    },
    Tag: {
      borderRadius: '999px',
      heightSmall: '22px',
      heightMedium: '26px',
      fontSizeSmall: '12px',
      fontSizeMedium: '12px',
      fontWeightStrong: '600',
    },
    Modal: {
      borderRadius: '18px',
      boxShadow: dark ? '0 24px 80px rgba(0,0,0,.6)' : '0 24px 80px rgba(15,23,42,.18)',
    },
    Dialog: {
      borderRadius: '18px',
    },
    Tabs: {
      tabBorderRadius: '10px',
      tabFontWeightActive: '700',
      tabFontWeight: '500',
      colorSegment: dark ? '#0f1729' : '#eef2ff',
      tabColorSegment: dark ? '#1b2743' : '#ffffff',
      tabTextColorLine: dark ? '#c3cde0' : '#475569',
      tabTextColorActiveLine: primary,
      barColor: primary,
    },
    DataTable: {
      borderRadius: '14px',
      thColor: dark ? '#17223c' : '#f8fafc',
      thTextColor: dark ? '#9fb0cc' : '#475569',
      tdColor: dark ? '#121a2e' : '#ffffff',
      borderColor: dark ? 'rgba(148,163,184,.14)' : 'rgba(15,23,42,.08)',
    },
    Drawer: {
      color: dark ? '#0f172a' : '#ffffff',
    },
    Dropdown: {
      borderRadius: '12px',
    },
    Popover: {
      borderRadius: '14px',
      padding: '14px',
    },
    Tooltip: {
      borderRadius: '8px',
    },
    Message: {
      borderRadius: '12px',
    },
    Notification: {
      borderRadius: '14px',
    },
    Alert: {
      borderRadius: '12px',
    },
    Collapse: {
      borderRadius: '12px',
    },
    Pagination: {
      itemBorderRadius: '8px',
    },
  }
  return overrides as GlobalThemeOverrides
}
