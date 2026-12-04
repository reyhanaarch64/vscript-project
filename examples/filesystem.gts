import std from "std:fs";

let message = "ditulis oleh geats";
std.fs.writeFile("output/message.txt", message);

if std.fs.exists("output/message.txt") {
    print(std.fs.readFile("output/message.txt"));
}
