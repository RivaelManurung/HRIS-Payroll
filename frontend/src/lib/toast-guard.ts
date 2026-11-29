import { toast } from "sonner";
import { friendlyMessage, GENERIC_MESSAGE } from "@/lib/error-message";

let installed = false;

// Safety net for any toast.error that is handed raw technical text: it is replaced by a plain message.
// Messages already written for users pass through untouched.
export function installToastGuard() {
  if (installed) return;
  installed = true;
  const original = toast.error.bind(toast);
  toast.error = ((message: Parameters<typeof toast.error>[0], data?: Parameters<typeof toast.error>[1]) =>
    original(typeof message === "string" ? friendlyMessage(message, GENERIC_MESSAGE) : message, data)) as typeof toast.error;
}
