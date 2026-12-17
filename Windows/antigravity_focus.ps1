$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName UIAutomationClient
Add-Type -AssemblyName UIAutomationTypes
$ae = [System.Windows.Automation.AutomationElement]
$ct = [System.Windows.Automation.ControlType]
$root = $ae::FromHandle([IntPtr][Int64]$env:PULSELINK_WINDOW)
$walker = [System.Windows.Automation.TreeWalker]::RawViewWalker
$panelId = 'antigravity.agentSidePanelInputBox'
# Older managed UIA clients do not always register UIA_AriaRolePropertyId.
try { $aria = [System.Windows.Automation.AutomationProperty]::LookupById(30101) }
catch { $aria = $null }

function RoleOf($item) {
    if ($aria) {
        $role = $item.GetCurrentPropertyValue($aria, $true)
        if ($role -is [string]) { return $role }
    }
    return ''
}

function WithinRoot($item) {
    for ($i = 0; $item -and $i -lt 48; $i++) {
        if ($item.Equals($root)) { return $true }
        $item = $walker.GetParent($item)
    }
    return $false
}

function AgentField($item, $hasPreset) {
    if (!$item) { return $false }
    $c = $item.Current
    if (!$c.IsEnabled -or $c.IsOffscreen -or $c.IsPassword -or !$c.IsKeyboardFocusable) { return $false }
    $role = RoleOf $item
    if ($role -eq 'searchbox') { return $false }
    if ($c.ControlType -ne $ct::Edit -and $c.ControlType -ne $ct::Document -and $role -ne 'textbox') { return $false }
    $label = $c.AutomationId + ' ' + $c.Name + ' ' + $c.HelpText
    if ($label -match 'search|find in|password|terminal|monaco-editor|code editor|搜索|查找|密码|终端|代码编辑器') { return $false }

    # Match the panel on the field or a raw ancestor, always inside the
    # selected HWND. The control view can omit the intermediate DOM group.
    $node = $item
    $panel = $false
    for ($i = 0; $node -and $i -lt 48 -and !$node.Equals($root); $i++) {
        if ($node.Current.AutomationId -eq $panelId) { $panel = $true }
        $node = $walker.GetParent($node)
    }
    if (!$node -or !$node.Equals($root)) { return $false }
    # Some Chromium providers omit DOM IDs. Require BOTH the agent toolbar
    # and a specific prompt label, and never select a lone generic edit.
    if (!$panel -and !($hasPreset -and $label -match 'ask anything|ask antigravity|message antigravity|向\s*Antigravity\s*提问|询问任何问题')) { return $false }
    $value = $null
    if ($item.TryGetCurrentPattern([System.Windows.Automation.ValuePattern]::Pattern, [ref]$value) -and $value.Current.IsReadOnly) { return $false }
    $ro = $null
    $text = $null
    if ($item.TryGetCurrentPattern([System.Windows.Automation.TextPattern]::Pattern, [ref]$text)) {
        $ro = $text.DocumentRange.GetAttributeValue([System.Windows.Automation.TextPattern]::IsReadOnlyAttribute)
        if ($ro -is [bool] -and $ro) { return $false }
    }
    # The outer document is never the composer. A document needs explicit
    # textbox semantics or positive evidence that it is writable.
    return $c.ControlType -eq $ct::Edit -or $role -eq 'textbox' -or $null -ne $value -or ($ro -is [bool] -and !$ro)
}

function CompetingInput($item) {
    if (!$item) { return $false }
    $c = $item.Current
    if ($c.ControlType -eq $ct::Document) {
        $text = $null
        if ($item.TryGetCurrentPattern([System.Windows.Automation.TextPattern]::Pattern, [ref]$text)) {
            $ro = $text.DocumentRange.GetAttributeValue([System.Windows.Automation.TextPattern]::IsReadOnlyAttribute)
            if ($ro -is [bool] -and !$ro) { return $true }
        }
    }
    return $c.IsPassword -or $c.ControlType -eq $ct::Edit -or $c.ControlType -eq $ct::ComboBox -or (RoleOf $item) -in @('textbox','searchbox')
}

function ResolveAgent {
    $before = $ae::FocusedElement
    if ($before -and !(WithinRoot $before)) { return 4 }
    if (AgentField $before $false) { return 0 }
    # Chromium may expose a keyboard-focusable Document rather than Edit.
    $edits = [System.Windows.Automation.PropertyCondition]::new($ae::ControlTypeProperty, $ct::Edit)
    $docs = [System.Windows.Automation.PropertyCondition]::new($ae::ControlTypeProperty, $ct::Document)
    $combos = [System.Windows.Automation.PropertyCondition]::new($ae::ControlTypeProperty, $ct::ComboBox)
    $filter = [System.Windows.Automation.OrCondition]::new($edits, $docs)
    $filter = [System.Windows.Automation.OrCondition]::new($filter, $combos)
    if ($aria) {
        $textbox = [System.Windows.Automation.PropertyCondition]::new($aria, 'textbox')
        $filter = [System.Windows.Automation.OrCondition]::new($filter, $textbox)
    }
    $items = $root.FindAll([System.Windows.Automation.TreeScope]::Descendants, $filter)
    $preset = $false
    foreach ($item in $items) {
        if ($item.Current.ControlType -eq $ct::ComboBox -and !$item.Current.IsOffscreen -and $item.Current.Name -like 'Agent permissions preset selector, current:*') {
            $preset = $true
            break
        }
    }
    if ($preset -and (AgentField $before $true)) {
        if (!$before.Equals($ae::FocusedElement)) { return 4 }
        return 0
    }
    if (CompetingInput $before) { return 4 }
    $chosen = $null
    foreach ($item in $items) {
        if (AgentField $item $preset) {
            if ($chosen) { return 2 }
            $chosen = $item
        }
    }
    if (!$chosen) { return 2 }
    $now = $ae::FocusedElement
    if ($now -and $now.Equals($chosen) -and (AgentField $now $preset)) { return 0 }
    if ($before -and !$before.Equals($now)) { return 4 }
    if (!$before -and $now) { return 4 }
    $chosen.SetFocus()
    for ($i = 0; $i -lt 6; $i++) {
        Start-Sleep -Milliseconds 35
        $now = $ae::FocusedElement
        if ($now -and $chosen.Equals($now) -and (AgentField $now $preset)) { return 0 }
        if (CompetingInput $now) { return 4 }
    }
    return 3
}

exit (ResolveAgent)
