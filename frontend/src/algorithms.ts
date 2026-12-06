export const variants = [
  { id: "ls-mcpp-overlap-pure", label: "N (nakładanie)" },
  { id: "ls-mcpp", label: "R (rozłączne)" },
  { id: "ls-mcpp-overlap", label: "H (hybrydowy)" },
] as const;

export function algorithmLabel(id: string): string {
  return variants.find((variant) => variant.id === id)?.label ?? id;
}

export function displayAlgorithmError(message: string): string {
  return [...variants].sort((a, b) => b.id.length - a.id.length)
    .reduce((text, variant) => text.replaceAll(variant.id, variant.label), message);
}
