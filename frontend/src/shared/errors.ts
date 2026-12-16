/** Go services already return messages written for the person at the screen. */
export function messageOf(error: unknown): string {
  return error instanceof Error && error.message ? error.message : "Beklenmeyen bir hata oluştu.";
}
