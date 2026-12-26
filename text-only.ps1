# Makes a copy of the AI model without its picture part. It shares the model's file, so nothing is downloaded and no
# disk space is used, and the original stays. Typed requests get the same answers and the model takes about 0.9 GB less.
# Duskgrass uses the copy when it is there. To go back: text-only.ps1 -Undo
param([switch]$Undo, [string]$Ollama = "ollama")
$ErrorActionPreference = "Stop"
$from = "qwen3.5:9b"
$copy = "qwen3.5:9b-text"
if ($Undo) { & $Ollama rm $copy; exit $LASTEXITCODE }

$lines = & $Ollama show $from --modelfile
if ($LASTEXITCODE -ne 0) { throw "$from is not on this PC" }
# The model has two files: its weights, and the smaller picture part.
$files = @($lines | Where-Object { $_ -match '^FROM ' } | ForEach-Object { $_.Substring(5).Trim() })
if ($files.Count -ne 2) { throw "Expected the weights and a picture part, found $($files.Count) files. Nothing was changed." }
$weights = $files | Sort-Object { (Get-Item -LiteralPath $_).Length } -Descending | Select-Object -First 1

$keep = @($lines | Where-Object { $_ -notmatch '^(FROM |#)' })
$modelfile = New-TemporaryFile
try {
    Set-Content -LiteralPath $modelfile -Value (@("FROM $weights") + $keep) -Encoding ascii
    & $Ollama create $copy -f $modelfile.FullName
    if ($LASTEXITCODE -ne 0) { throw "Ollama could not make the copy" }
} finally { Remove-Item -LiteralPath $modelfile }
"Made $copy"
