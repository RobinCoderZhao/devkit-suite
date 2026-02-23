import React from "react";

export function Logo({ className = "w-6 h-6", 'aria-label': ariaLabel, ...props }: React.ComponentProps<'svg'>) {
    return (
        <svg
            viewBox="0 0 24 24"
            fill="none"
            xmlns="http://www.w3.org/2000/svg"
            className={className}
            aria-label={ariaLabel || "Vantage Logo"}
            {...props}
        >
            <path
                d="M12 22L22 3H15L12 8.5L9 3H2L12 22Z"
                fill="currentColor"
            />
        </svg>
    );
}
