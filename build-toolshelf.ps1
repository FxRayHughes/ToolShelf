#Requires -Version 7.3
param(
    [ValidateSet('windows','linux','darwin','all')] [string]$Target = (go env GOHOSTOS),
    [ValidateSet('amd64','arm64','all')] [string]$Arch = (go env GOHOSTARCH)
)
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$python = if ($IsWindows) { 'python' } else { 'python3' }
& $python "$PSScriptRoot/build-toolshelf.py" --target $Target --arch $Arch
