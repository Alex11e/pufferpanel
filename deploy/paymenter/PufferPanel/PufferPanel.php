<?php

namespace Paymenter\Extensions\Servers\PufferPanel;

use App\Attributes\ExtensionMeta;
use App\Classes\Extension\Server;
use App\Models\Service;
use Illuminate\Http\Client\ConnectionException;
use Illuminate\Support\Facades\Http;

#[ExtensionMeta(
    name: 'PufferPanel',
    description: 'PufferPanel OAuth connection. Automatic server provisioning is not available.',
    version: '0.1.0',
    author: 'PufferPanel'
)]
class PufferPanel extends Server
{
    public function getConfig($values = []): array
    {
        return [
            [
                'name' => 'host',
                'label' => 'PufferPanel HTTPS URL',
                'type' => 'text',
                'required' => true,
                'validation' => 'url',
            ],
            [
                'name' => 'client_id',
                'label' => 'OAuth client ID',
                'type' => 'text',
                'required' => true,
            ],
            [
                'name' => 'client_secret',
                'label' => 'OAuth client secret',
                'type' => 'text',
                'required' => true,
                'encrypted' => true,
            ],
        ];
    }

    public function testConfig(): bool|string
    {
        $host = rtrim((string) $this->config('host'), '/');
        $parts = parse_url($host);
        if (!is_array($parts) || ($parts['scheme'] ?? '') !== 'https' || empty($parts['host']) ||
            isset($parts['user']) || isset($parts['pass']) || isset($parts['query']) || isset($parts['fragment'])) {
            return 'Enter a PufferPanel HTTPS URL without credentials, query or fragment.';
        }

        $clientId = (string) $this->config('client_id');
        $secret = (string) $this->config('client_secret');
        if ($clientId === '' || $secret === '') {
            return 'The OAuth client ID and secret are required.';
        }

        try {
            $token = Http::acceptJson()->asForm()->withoutRedirecting()->timeout(10)
                ->post($host . '/oauth2/token', [
                    'grant_type' => 'client_credentials',
                    'client_id' => $clientId,
                    'client_secret' => $secret,
                ]);
            if (!$token->successful() || !is_string($token->json('access_token')) || $token->json('access_token') === '') {
                return 'PufferPanel OAuth authentication failed (HTTP ' . $token->status() . ').';
            }

            $nodes = Http::acceptJson()->withToken($token->json('access_token'))
                ->withoutRedirecting()->timeout(10)->get($host . '/api/nodes');
            if (!$nodes->successful() || !is_array($nodes->json())) {
                return 'PufferPanel node access failed (HTTP ' . $nodes->status() . '); the account needs nodes.view.';
            }
        } catch (ConnectionException $e) {
            return 'Cannot reach PufferPanel over HTTPS; check the URL, DNS and TLS certificate.';
        }

        return true;
    }

    public function getProductConfig($values = []): array
    {
        return [];
    }

    public function createServer(Service $service, $settings, $properties)
    {
        throw new \RuntimeException('PufferPanel automatic server provisioning is not implemented.');
    }
}
