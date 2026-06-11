import type { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { z } from "zod";
import { createIssue, getLabelIds } from "../linear.js";
import { EntityTypeSchema, maskTicket } from "../pii.js";
import { getTicket } from "../tickets.js";

/**
 * Map the customer-reported severity to a Linear priority (0 none, 1 urgent … 4 low).
 * This is a deterministic lookup, not an LLM call: the input is already a structured
 * enum, so a table is simpler, faster, and can't return an invalid value. The LLM
 * earns its place one step over, on a real classification task — assigning issue
 * labels (see src/pii.ts).
 */
const PRIORITY_BY_SEVERITY = {
  critical: 1,
  high: 2,
  medium: 3,
  low: 4,
} as const;

/**
 * Register the `escalate_ticket` tool: support → engineering handoff.
 *
 * The ticket body no longer crosses the boundary verbatim. An LLM rewrites
 * it first — PII out, placeholders in — and classifies the issue against the
 * workspace's labels (src/pii.ts). The issue that lands in Linear carries
 * the masked body, non-PII metadata, and the ticket UUID; anyone who
 * legitimately needs the customer's identity follows the UUID back into the
 * support system, where PII is allowed to live. Linear itself still gets
 * the shared god key for one more chapter.
 */
export function registerEscalateTicket(server: McpServer): void {
  server.registerTool(
    "escalate_ticket",
    {
      title: "Escalate ticket to engineering",
      description:
        "Escalate a customer support ticket to the engineering team by creating a Linear issue from it. " +
        "The ticket body is masked server-side before posting: PII is replaced with placeholders and the " +
        "issue is labeled automatically. Use this when a ticket needs an engineering fix rather than a " +
        "support workaround.",
      inputSchema: {
        ticketId: z.string().uuid().describe("UUID of the support ticket to escalate"),
      },
      outputSchema: {
        ticketId: z.string().uuid(),
        issueId: z.string().describe("Linear issue ID (use with delete_issue)"),
        identifier: z.string().describe("Human-readable issue identifier, e.g. ENG-123"),
        url: z.string().describe("Link to the created Linear issue"),
        maskedText: z.string().describe("The ticket body as it was posted to Linear, PII masked"),
        detectedEntities: z
          .array(z.object({ type: EntityTypeSchema, placeholder: z.string() }))
          .describe("What was masked: types and placeholders only, never the original values"),
      },
    },
    async ({ ticketId }, extra) => {
      // The datastore read inside this tool is a read like any other: it
      // happens as the caller, so it needs the caller's verified token.
      const auth = extra.authInfo;
      if (!auth) {
        throw new Error("Request has no auth info — is requireBearerAuth mounted on /mcp?");
      }

      const ticket = await getTicket(ticketId, auth);
      if (!ticket) {
        throw new Error(`No support ticket found with id ${ticketId}`);
      }

      // Rewrite the body before it crosses the boundary. Past this line,
      // nothing downstream ever sees the raw ticket.
      const masked = await maskTicket(ticket.body, auth);

      const title = `[support-escalation] ${ticket.subject}`;
      // Masked body + non-PII metadata + the ticket UUID. The customer's
      // contact fields stay behind in the support system, where they belong.
      const description = [
        masked.maskedText,
        "---",
        `**Plan:** ${ticket.plan_tier} · **Severity:** ${ticket.severity}`,
        `**Support ticket:** ${ticket.id}`,
      ].join("\n\n");

      const priority = PRIORITY_BY_SEVERITY[ticket.severity];
      const labelIds = await getLabelIds(masked.labels);
      const issue = await createIssue(title, description, priority, labelIds);

      const result = {
        ticketId: ticket.id,
        issueId: issue.id,
        identifier: issue.identifier,
        url: issue.url,
        maskedText: masked.maskedText,
        detectedEntities: masked.detectedEntities,
      };
      return {
        content: [{ type: "text", text: JSON.stringify(result, null, 2) }],
        structuredContent: result,
      };
    },
  );
}
