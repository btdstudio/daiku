import type { Code, Root, RootContent } from "mdast";

/** Numbers the fenced `mermaid` blocks in document order as `data-mermaid`, nested ones too. */
export function remarkMermaid() {
  return (tree: Root) => {
    let next = 0;
    const walk = (node: Root | RootContent) => {
      if (node.type === "code" && (node as Code).lang === "mermaid") {
        const data = (node.data ??= {}) as { hProperties?: Record<string, unknown> };
        data.hProperties = { ...data.hProperties, "data-mermaid": String(next++) };
      }
      if ("children" in node) for (const child of node.children) walk(child);
    };
    walk(tree);
  };
}
