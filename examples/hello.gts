import std from "std:io";

function greet(name) {
    return "halo, " + name;
}

let names = ["rei", "hana"];
for i in 0..1 {
    std.io.print(greet(names[i]));
}
