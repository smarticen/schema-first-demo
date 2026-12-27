import { cva, type VariantProps } from "class-variance-authority";
import type { ComponentProps } from "react";
import { cn } from "@/lib/utils.js";

const buttonVariants = cva(
  "inline-flex min-h-12 cursor-pointer items-center justify-center gap-1.5 rounded-xl px-5 py-2 font-semibold disabled:pointer-events-none disabled:opacity-60 [&_svg]:size-5",
  {
    variants: {
      variant: {
        default: "bg-primary text-primary-foreground hover:brightness-90",
        secondary: "bg-secondary text-secondary-foreground hover:brightness-95",
        destructive: "bg-destructive text-white hover:brightness-90",
        ghost: "text-muted-foreground hover:bg-accent hover:text-accent-foreground",
      },
      size: { default: "", icon: "size-12 p-0" },
    },
    defaultVariants: { variant: "default", size: "default" },
  },
);

function Button({
  className,
  variant,
  size,
  type = "button",
  ...props
}: ComponentProps<"button"> & VariantProps<typeof buttonVariants>) {
  return <button type={type} className={cn(buttonVariants({ variant, size, className }))} {...props} />;
}

export { Button, buttonVariants };
