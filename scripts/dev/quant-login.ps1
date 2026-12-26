param([switch]$Setup)

$ErrorActionPreference = 'Stop'
$key = 'QUANTSAAS_LOCAL_LOGIN'
$api = 'http://127.0.0.1:8080/api/v1/auth'
$env:QUANTSAAS_API_TOKEN = $null
if ($Setup) {
    $email = (Read-Host 'QuantSaaS email').Trim()
    $password = Read-Host 'QuantSaaS password' -AsSecureString
    if (!$email -or !$password.Length) { throw 'Email and password are required.' }
    $credential = [pscredential]::new($email, $password)
    $body = @{email=$email; password=$credential.GetNetworkCredential().Password} | ConvertTo-Json -Compress
} else {
    $saved = [Environment]::GetEnvironmentVariable($key, 'User')
    if (!$saved) { throw 'Local login not configured. Run quant-login.ps1 -Setup once.' }
    try {
        $secret = ConvertTo-SecureString -String $saved
        $body = [pscredential]::new('local', $secret).GetNetworkCredential().Password
    } catch { throw 'Cannot decrypt local login. Run quant-login.ps1 -Setup again.' }
}

# Never send credentials through a proxy or follow a redirect.
Add-Type -AssemblyName System.Net.Http
$handler = [System.Net.Http.HttpClientHandler]::new()
$handler.UseProxy = $false
$handler.AllowAutoRedirect = $false
$client = [System.Net.Http.HttpClient]::new($handler)
$client.Timeout = [TimeSpan]::FromSeconds(5)
try {
    $content = [System.Net.Http.StringContent]::new($body, [Text.Encoding]::UTF8, 'application/json')
    $login = $client.PostAsync("$api/login", $content).GetAwaiter().GetResult()
    if (!$login.IsSuccessStatusCode) { throw "Login HTTP $([int]$login.StatusCode)" }
    $token = ($login.Content.ReadAsStringAsync().GetAwaiter().GetResult() | ConvertFrom-Json).token
    if (!$token) { throw 'Missing API token.' }
    $client.DefaultRequestHeaders.Authorization = [System.Net.Http.Headers.AuthenticationHeaderValue]::new('Bearer', $token)
    $me = $client.GetAsync("$api/me").GetAwaiter().GetResult()
    if (!$me.IsSuccessStatusCode) { throw "Account check HTTP $([int]$me.StatusCode)" }
    if ($Setup) {
        $encrypted = ConvertFrom-SecureString (ConvertTo-SecureString $body -AsPlainText -Force)
        [Environment]::SetEnvironmentVariable($key, $encrypted, 'User')
    }
    $env:QUANTSAAS_API_TOKEN = $token
    Write-Host 'QuantSaaS API login OK'
} finally {
    $client.Dispose()
}
