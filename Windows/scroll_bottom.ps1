$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName UIAutomationClient
Add-Type -AssemblyName UIAutomationTypes
Add-Type -AssemblyName WindowsBase
$ae = [System.Windows.Automation.AutomationElement]
$root = $ae::FromHandle([IntPtr][Int64]$env:PULSELINK_WINDOW)
$point = [System.Windows.Point]::new([double]$env:SHARKODE_X, [double]$env:SHARKODE_Y)
$item = $ae::FromPoint($point)
$walker = [System.Windows.Automation.TreeWalker]::RawViewWalker
$scroll = $null
while ($item) {
    if (!$scroll) {
        $candidate = $null
        if ($item.TryGetCurrentPattern([System.Windows.Automation.ScrollPattern]::Pattern, [ref]$candidate) -and $candidate.Current.VerticallyScrollable) {
            $scroll = $candidate
        }
    }
    if ($item.Equals($root)) {
        if (!$scroll) { exit 2 }
        $scroll.SetScrollPercent([System.Windows.Automation.ScrollPattern]::NoScroll, 100)
        exit 0
    }
    $item = $walker.GetParent($item)
}
exit 3
