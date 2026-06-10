import type { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { z } from "zod";
import { createIssue } from "../linear.js";
import { getTicket } from "../tickets.js";

/**
 * Register the `escalate_ticket` tool: support → engineering handoff.
 *
 * Right now this copies the ticket VERBATIM into Linear — body, customer
 * contact details, everything. Engineering's issue tracker is outside the
 * support compliance boundary, so this is a PII leak. Later in the workshop
 * an LLM masks the ticket before it crosses over.
 */
export function registerEscalateTicket(server: McpServer): void {
  server.registerTool(
    "escalate_ticket",
    {
      title: "Escalate ticket to engineering",
      description:
        "Escalate a customer support ticket to the engineering team by creating a Linear issue from it. " +
        "Use this when a ticket needs an engineering fix rather than a support workaround.",
      inputSchema: {
        ticketId: z.string().uuid().describe("UUID of the support ticket to escalate"),
      },
      outputSchema: {
        ticketId: z.string().uuid(),
        issueId: z.string().describe("Linear issue ID (use with delete_issue)"),
        identifier: z.string().describe("Human-readable issue identifier, e.g. ENG-123"),
        url: z.string().describe("Link to the created Linear issue"),
      },
    },
    async ({ ticketId }) => {
      const ticket = getTicket(ticketId);
      if (!ticket) {
        throw new Error(`No support ticket found with id ${ticketId}`);
      }

      const title = `[Escalation] ${ticket.subject}`;
      const description = [
        ticket.body,
        "---",
        `**Customer:** ${ticket.customer_name} (${ticket.email}, ${ticket.phone})`,
        `**Plan:** ${ticket.plan_tier} · **Severity:** ${ticket.severity}`,
        `**Support ticket:** ${ticket.id}`,
      ].join("\n\n");

      const issue = await createIssue(title, description);

      const result = {
        ticketId: ticket.id,
        issueId: issue.id,
        identifier: issue.identifier,
        url: issue.url,
      };
      return {
        content: [{ type: "text", text: JSON.stringify(result, null, 2) }],
        structuredContent: result,
      };
    },
  );
}
