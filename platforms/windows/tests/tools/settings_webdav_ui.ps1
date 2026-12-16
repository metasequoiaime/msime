# 合成 WinUI 设置窗口的 WebDAV 配置、重开与停止验证。
function Assert-SettingsWebDav($window) {
    $path = Join-Path $state 'preferences.json'
    $server = 'http://127.0.0.1:9/synthetic-dav'
    function Get-WebDavConfig {
        $document = (Read-SettingsSnapshotText $path) | ConvertFrom-Json
        $property = $document.preferences.PSObject.Properties['settings_sync_webdav']
        if ($property) { return $property.Value }
        return $null
    }
    function Wait-WebDavElement($parent, [string]$id, [switch]$Enabled) {
        $deadline = [DateTime]::UtcNow.AddSeconds(15)
        do {
            $element = Find-ById $parent $id
            if ($element -and (-not $Enabled -or $element.Current.IsEnabled)) { return $element }
            Start-Sleep -Milliseconds 150
        } while ([DateTime]::UtcNow -lt $deadline)
        throw "Missing WebDAV settings control: $id"
    }
    function Invoke-WebDavElement($element) {
        $element.GetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern).Invoke()
    }
    function Open-WebDavDialog {
        Invoke-WebDavElement (Wait-WebDavElement $window 'account-settings-webdav' -Enabled)
        Wait-WebDavElement $window 'settings-webdav-dialog'
    }
    function Set-WebDavField($dialog, $id, $value) {
        (Wait-WebDavElement $dialog $id -Enabled).GetCurrentPattern([System.Windows.Automation.ValuePattern]::Pattern).SetValue($value)
    }
    function Close-WebDavDialog($dialog) {
        $close = Find-ByName $dialog '关闭'
        if (-not $close) { throw 'Missing WebDAV dialog close button' }
        Invoke-WebDavElement $close
        $deadline = [DateTime]::UtcNow.AddSeconds(10)
        while ((Find-ById $window 'settings-webdav-dialog') -and [DateTime]::UtcNow -lt $deadline) { Start-Sleep -Milliseconds 150 }
        if (Find-ById $window 'settings-webdav-dialog') { throw 'WebDAV dialog did not close' }
    }

    $dialog = Open-WebDavDialog
    $password = Wait-WebDavElement $dialog 'settings-webdav-password' -Enabled
    if (-not $password.Current.IsPassword) { throw 'WebDAV app password is not masked' }
    if ((Find-ById $dialog 'settings-webdav-save').Current.IsEnabled) { throw 'Empty WebDAV connection can be saved' }
    Set-WebDavField $dialog 'settings-webdav-url' $server
    Set-WebDavField $dialog 'settings-webdav-username' 'synthetic-user'
    Set-WebDavField $dialog 'settings-webdav-password' 'synthetic-app-password'
    if (Get-WebDavConfig) { throw 'WebDAV connection draft was written before saving' }
    Invoke-WebDavElement (Wait-WebDavElement $dialog 'settings-webdav-save' -Enabled)
    Wait-WebDavElement $dialog 'settings-webdav-register' -Enabled | Out-Null
    $configuration = Get-WebDavConfig
    if (-not $configuration -or $configuration.url -ne $server -or $configuration.username -ne 'synthetic-user') { throw 'WebDAV connection did not persist' }
    if (Test-Path (Join-Path $state 'settings-sync') -PathType Container) { throw 'Saving the connection registered a device' }
    Close-WebDavDialog $dialog

    $dialog = Open-WebDavDialog
    $url = Wait-WebDavElement $dialog 'settings-webdav-url' -Enabled
    if ($url.GetCurrentPattern([System.Windows.Automation.ValuePattern]::Pattern).Current.Value -ne $server) { throw 'Opening the WebDAV settings did not load the saved connection' }
    Wait-WebDavElement $dialog 'settings-webdav-register' -Enabled | Out-Null
    if ((Find-ById $dialog 'settings-webdav-sync').Current.IsEnabled) { throw 'Unregistered device is allowed to sync' }
    Save-Window $window 'light-settings-webdav-configured.png'
    Set-WebDavField $dialog 'settings-webdav-url' 'http://127.0.0.1:9/another-drive'
    $deadline = [DateTime]::UtcNow.AddSeconds(10)
    while (((Find-ById $dialog 'settings-webdav-save').Current.IsEnabled) -and [DateTime]::UtcNow -lt $deadline) { Start-Sleep -Milliseconds 150 }
    if ((Find-ById $dialog 'settings-webdav-save').Current.IsEnabled) { throw 'Changing WebDAV server can reuse saved credentials' }
    Invoke-WebDavElement (Wait-WebDavElement $dialog 'settings-webdav-stop' -Enabled)
    if (-not (Get-WebDavConfig)) { throw 'Opening stop confirmation cleared the drive' }
    Invoke-WebDavElement (Wait-WebDavElement $dialog 'settings-webdav-confirm' -Enabled)
    $deadline = [DateTime]::UtcNow.AddSeconds(10)
    while (((Find-ById $dialog 'settings-webdav-stop') -or (Get-WebDavConfig)) -and [DateTime]::UtcNow -lt $deadline) { Start-Sleep -Milliseconds 150 }
    Wait-WebDavElement $dialog 'settings-webdav-url' -Enabled | Out-Null
    if (Get-WebDavConfig) { throw 'Confirming stop did not clear the WebDAV connection' }
    Close-WebDavDialog $dialog
    Write-Host 'Windows WebDAV settings draft, masking, save, reload and confirmed stop passed'
}
