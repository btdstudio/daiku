import * as React from "react"
import { cn } from "cn"
import { Group, Panel, Separator } from "react-resizable-panels"

function ResizableGroup({ className, ...props }: React.ComponentProps<typeof Group>) {
  return <Group data-slot="resizable-group" className={cn("h-full w-full", className)} {...props} />
}

function ResizablePanel(props: React.ComponentProps<typeof Panel>) {
  return <Panel data-slot="resizable-panel" {...props} />
}

/** A 1px `line` seam. `prompt` on hover, while dragging and on focus. */
function ResizableHandle({ className, ...props }: React.ComponentProps<typeof Separator>) {
  return (
    <Separator
      data-slot="resizable-handle"
      className={cn(
        "w-px shrink-0 bg-line outline-none transition-colors hover:bg-prompt focus-visible:bg-prompt data-[separator=active]:bg-prompt",
        className,
      )}
      {...props}
    />
  )
}

export { ResizableGroup, ResizablePanel, ResizableHandle }
