param([string]$BinaryPath = "$PSScriptRoot\..\..\app\flow-insights-api.exe")
$serviceName = "flow-insights-api"
sc.exe create $serviceName binPath= "`"$BinaryPath`"" start= auto
sc.exe description $serviceName "ETL Madness Flow Insights API"
