/**
 * PII masking + issue classification, in one structured LLM call.
 *
 * This is the server-side fix for the content leak: the ticket body is
 * rewritten before it crosses the compliance boundary into Linear, with
 * every piece of PII replaced by a placeholder. The same call classifies
 * the issue against the workspace's label set, because that's the part of
 * this tool that genuinely needs judgment. (Priority stays a lookup table
 * in escalate-ticket.ts — the model only earns its place where the answer
 * isn't already deterministic.)
 *
 * The Anthropic API key is born vaulted: it never appears in .env. It's
 * exchanged per request from Keycard's vault, exactly like the Supabase
 * key in tickets.ts — same call, different credential coming back.
 */
import { createAnthropic } from "@ai-sdk/anthropic";
import type { AuthInfo } from "@modelcontextprotocol/sdk/server/auth/types.js";
import { Output, generateText } from "ai";
import { z } from "zod";
import { exchangeForCredential } from "./keycard.js";

// The Anthropic API base URL doubles as the vault resource identifier
// registered in your zone — exact string match, like every exchange.
const ANTHROPIC_API_URL = "https://api.anthropic.com";

/** The kinds of PII the masking pass looks for. */
export const EntityTypeSchema = z.enum([
  "NAME",
  "EMAIL",
  "PHONE",
  "SSN",
  "ADDRESS",
  "CREDIT_CARD",
  "CREDENTIAL",
]);

export type EntityType = z.infer<typeof EntityTypeSchema>;

/**
 * The workspace's issue labels, exactly as they exist in Linear. The model
 * can only ever answer with names from this list; escalate-ticket.ts maps
 * the names to label IDs at runtime (Linear's API matches IDs, not names).
 */
export const ISSUE_LABELS = [
  "payments",
  "webhooks",
  "data-export",
  "auth",
  "frontend",
  "api",
  "infrastructure",
  "notifications",
] as const;

const MaskResultSchema = z.object({
  maskedText: z
    .string()
    .describe("The full ticket body, rewritten with every piece of PII replaced by its placeholder"),
  detectedEntities: z
    .array(
      z.object({
        type: EntityTypeSchema,
        placeholder: z.string().describe('The placeholder used in maskedText, e.g. "[EMAIL_1]"'),
      }),
    )
    .describe("One entry per masked value: type and placeholder only, never the original value"),
  labels: z
    .array(z.enum(ISSUE_LABELS))
    .describe("One to three labels classifying the technical issue"),
});

export type MaskResult = z.infer<typeof MaskResultSchema>;

const SYSTEM_PROMPT = `You sanitize customer support tickets before they cross into engineering's issue tracker, which is not allowed to hold customer PII.

Rewrite the ticket body with every piece of personally identifiable information replaced by a bracketed placeholder: names, email addresses, phone numbers, social security numbers, postal addresses, payment card numbers, and credentials of any kind (passwords, API keys, tokens, signing secrets). Number placeholders of the same type ([EMAIL_1], [EMAIL_2]) so the text stays readable. PII often arrives inside pasted artifacts — forms, configs, CSV rows, request logs — so mask the values wherever they appear, but keep every technical detail intact: the symptoms are why this ticket is being escalated.

Report each masked value in detectedEntities as its type and placeholder only. Never repeat an original value anywhere in your output.

Then classify the issue with one to three labels. Where they border each other: "api" is inbound requests the customer makes to us, "webhooks" is outbound machine-to-machine events we send, "notifications" is outbound human-facing messages (email, SMS, push).`;

/**
 * Mask a ticket body and classify it, as the calling user.
 *
 * Raw PII exists only inside this call: the unmasked text goes to the model,
 * and everything that comes back — masked text, entity types, placeholders,
 * labels — is safe to post, log, and return up the tool chain.
 */
export async function maskTicket(text: string, auth: AuthInfo): Promise<MaskResult> {
  // The same exchange as the datastore read, against a different resource.
  // The vault answers with Anthropic's static API key instead of a scoped
  // token — the call site can't tell, but the audit log records both.
  const apiKey = await exchangeForCredential(auth.token, ANTHROPIC_API_URL);
  // Pin the endpoint as well as the key. Left unset, the provider falls back
  // to an ambient ANTHROPIC_BASE_URL env var — and the shell a coding agent
  // launches this server from often has one. Nothing in this module should
  // come from the environment; the credential already doesn't.
  const anthropic = createAnthropic({ apiKey, baseURL: `${ANTHROPIC_API_URL}/v1` });

  const { output } = await generateText({
    model: anthropic("claude-haiku-4-5"),
    system: SYSTEM_PROMPT,
    prompt: text,
    output: Output.object({ schema: MaskResultSchema }),
  });
  return output;
}
