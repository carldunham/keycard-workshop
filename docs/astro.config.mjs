// @ts-check
import { defineConfig } from 'astro/config';
import starlight from '@astrojs/starlight';

// https://astro.build/config
export default defineConfig({
	site: 'https://keycard-workshop.vercel.app', // TODO: set real deploy URL
	integrations: [
		starlight({
			title: 'Workshop',
			description:
				'Build an LLM-enhanced MCP server protected by Keycard — from scratch.',
			logo: {
				// Keycard wordmark; Starlight swaps by color scheme.
				light: './public/logo/light.svg',
				dark: './public/logo/dark.svg',
				replacesTitle: false,
			},
			favicon: '/favicon.svg',
			customCss: ['./src/styles/theme.css'],
			social: [
				{
					icon: 'github',
					label: 'Workshop repo',
					href: 'https://github.com/keycardai/keycard-workshop', // TODO: confirm repo URL
				},
			],
			sidebar: [
				{ label: 'Start here', slug: 'index' },
				{ label: 'Before you begin', slug: 'prerequisites' },
				{
					label: 'Chapters',
					items: [
						{ label: '0 · Clone the insecure v1', slug: 'chapters/00-clone' },
						{ label: '1 · Set up Keycard', slug: 'chapters/01-keycard-setup' },
						{ label: '2 · Protect the endpoint', slug: 'chapters/02-protect' },
						{ label: '3 · Sign in your agent', slug: 'chapters/03-agent-login' },
						{ label: '4 · Read from a real datastore', slug: 'chapters/04-datastore' },
						{ label: '5 · Mask PII with an LLM', slug: 'chapters/05-llm-masking' },
						{ label: '6 · Delegate access to Linear', slug: 'chapters/06-linear-oauth' },
						{ label: '7 · Block overreach with policy', slug: 'chapters/07-policy' },
						{ label: '8 · The finished server', slug: 'chapters/08-walkthrough' },
					],
				},
				{
					label: 'Reference',
					items: [
						{ label: 'Checkpoints', slug: 'reference/checkpoints' },
						{ label: 'Troubleshooting', slug: 'reference/troubleshooting' },
					],
				},
			],
		}),
	],
});
